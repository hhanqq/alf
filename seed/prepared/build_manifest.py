#!/usr/bin/env python3
"""Package the read-only export.sql result. No database connection or external calls."""
import hashlib
import json
import sys
from pathlib import Path


def encoded(value):
    return json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(',', ':')).replace('\u2028', '\\u2028').replace('\u2029', '\\u2029').encode()


def digest(value):
    return hashlib.sha256(encoded(value)).hexdigest()


def refs(value):
    if isinstance(value, dict):
        for key, child in value.items():
            if key == 'sources' and isinstance(child, list):
                yield from (item for item in child if isinstance(item, str))
            else:
                yield from refs(child)
    elif isinstance(value, list):
        for child in value:
            yield from refs(child)


def main():
    raw_path = Path(sys.argv[1])
    output = Path(sys.argv[2] if len(sys.argv) > 2 else Path(__file__).parent)
    data = json.loads(raw_path.read_text())
    tables = data['tables']
    by_id = {name: {str(row['id']): row for row in tables[name]} for name in ('news', 'analytics_chunks', 'bank_forecasts')}
    profiles = {row['company_id']: row for row in data['required_profiles']}
    markets = {}
    for row in tables['market_data']:
        if row['source'] == 'cbr' and row['date'] >= markets.get(row['indicator'], {}).get('date', ''):
            markets[row['indicator']] = row
    snapshots = []
    for name, owner_type in [('insights', 'insight'), ('impact_assessments', 'assessment')]:
        for row in tables[name]:
            owner = f"insight:{row['id']}" if name == 'insights' else f"assessment:{row['company_id']}:{row['user_role']}:{row['story_id']}"
            for ref in sorted(set(refs(row['payload']))):
                kind, key = ref.split(':', 1)
                table = {'news': 'news', 'chunk': 'analytics_chunks', 'forecast': 'bank_forecasts'}.get(kind)
                if table:
                    material = by_id[table][key]
                elif kind == 'market':
                    table = 'market_data'
                    material = markets[key]
                    key = key + '|' + material['date']
                elif kind in ('feature', 'counterparty'):
                    table = 'company_profiles'
                    key = row['company_id']
                    material = profiles[key]
                else:
                    raise ValueError(f'Unsupported source ref {owner}: {ref}')
                snapshots.append({'owner': owner, 'company_id': row['company_id'], 'user_role': row['user_role'],
                                  'ref': ref, 'table': table, 'key': key, 'sha256': digest(material)})
    data['source_snapshots'] = snapshots
    snapshot_bytes = (json.dumps(data, ensure_ascii=False, sort_keys=True, indent=2) + '\n').encode()
    output.mkdir(parents=True, exist_ok=True)
    (output / 'snapshot.json').write_bytes(snapshot_bytes)
    context_counts = []
    for context in data['contexts']:
        matches = lambda row: all(row[key] == context[key] for key in ('company_id', 'user_role'))
        context_counts.append({**context, 'news': sum(matches(row) for row in tables['feed_items']),
                               'insights': sum(matches(row) for row in tables['insights']),
                               'assessments': sum(matches(row) for row in tables['impact_assessments'])})
    root = Path(__file__).resolve().parents[2]
    paths = ['seed/analytics.json', 'data/analytics/chunks.json', 'data/df_Fid_Uid_link_hack.csv.gz',
             'data/df_Uid_data_hack.csv.gz', 'data/df_Uid_payment_hack.csv.gz']
    manifest = {'format': 'alf-prepared-business-v1', 'captured_at': data['captured_at'],
                'snapshot_file': 'snapshot.json', 'snapshot_sha256': hashlib.sha256(snapshot_bytes).hexdigest(),
                'snapshot_bytes': len(snapshot_bytes), 'counts': {name: len(rows) for name, rows in tables.items()},
                'source_snapshots': len(snapshots), 'contexts': context_counts,
                'news_dates': {'from': min(row['published_at'] or row['fetched_at'] for row in tables['news']),
                               'to': max(row['published_at'] or row['fetched_at'] for row in tables['news'])},
                'market_dates': {'from': min(row['date'] for row in tables['market_data']), 'to': max(row['date'] for row in tables['market_data'])},
                'prerequisites': [{'path': path, 'sha256': hashlib.sha256((root / path).read_bytes()).hexdigest()} for path in paths],
                'provenance': ['Public RSS/web publications saved by the application; original URLs and content completeness retained.',
                               'Previously completed real-model analyses and current-profile preliminary assessments; no new model calls.',
                               'Bank analytics from bundled case documents and OCR; official CBR market data already stored locally.',
                               'Case company/profile facts come only from existing importer/profiler, checked by profile_hash.'],
                'limitations': ['A dated fallback dataset, not a live news feed or a new verification of past model output.',
                                'Some roles have no prepared full analysis; no role or profile hash was reassigned.',
                                'Source snapshots describe saved material at export time; historical model inputs and private agent traces are not exported.',
                                'Partial, inaccessible or restricted source content remains explicitly labelled as such.'],
                'excluded': ['synthetic/demo/manual news', 'stub/mock/fallback model output', 'users/passwords/sessions',
                             'private chats/conversations/collections', 'agent runs/steps/LLM logs/budgets', 'embeddings/vector indexes']}
    (output / 'manifest.json').write_text(json.dumps(manifest, ensure_ascii=False, sort_keys=True, indent=2) + '\n')
    print(json.dumps({'bytes': len(snapshot_bytes), 'sha256': manifest['snapshot_sha256'], 'counts': manifest['counts'], 'source_snapshots': len(snapshots)}, ensure_ascii=False))


if __name__ == '__main__':
    main()
