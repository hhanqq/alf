"""Read-only data checks for twenty demo contexts; login/role cookies stay in memory.

No insight, chat, research or LLM generation endpoints are called.
"""
import argparse
import http.cookiejar
import json
import os
import urllib.error
import urllib.request
from collections import Counter
from datetime import datetime, timezone, timedelta
from pathlib import Path

MATRIX={
 'infra':['ceo','cfo','chief_accountant','procurement_head'],
 'parts':['owner','commercial_director','procurement_head','foreign_trade_head'],
 'food':['ceo','commercial_director','logistics_head','hr_director'],
 'fuel':['cfo','treasurer','procurement_head','foreign_trade_head'],
 'logistics':['owner','cfo','logistics_head','hr_director'],
}
ALIASES={'commercial_director':'commercial','procurement_head':'procurement','foreign_trade_head':'foreign_trade','hr_director':'hr'}

def main():
    parser=argparse.ArgumentParser()
    parser.add_argument('--base-url',default='http://127.0.0.1:8080')
    parser.add_argument('--out',required=True)
    parser.add_argument('--min-items',type=int,default=1)
    args=parser.parse_args()
    report={'checked_at':datetime.now(timezone.utc).isoformat(),'contexts':[],'errors':[]}
    for login,roles in MATRIX.items():
        client=urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
        def call(path,body=None):
            raw=json.dumps(body).encode() if body is not None else None
            req=urllib.request.Request(args.base_url+path,data=raw,headers={'Content-Type':'application/json'})
            with client.open(req,timeout=45) as response:return json.load(response)
        try:
            user=call('/api/session',{'login':login,'password':os.getenv('DEMO_PASSWORD','alfa-demo-2026')})
            available={row['id'] for row in call('/api/session/roles')['roles']}
        except Exception as error:
            report['errors'].append({'company':login,'stage':'login','error':str(error)});continue
        identity=(user['id'],user['company_id'])
        for role in roles:
            try:
                backend_role=role if role in available else ALIASES.get(role,role)
                assert backend_role in available,'expected company role unavailable'
                user=call('/api/session/role',{'role':backend_role})
                assert (user['id'],user['company_id'])==identity,'role changed identity'
                assert user['role']==backend_role,'role context mismatch'
                feed=call('/api/feed?limit=100') or []
                backdrop=call('/api/backdrop')
                assert backdrop['total']==len(backdrop['entries']),'backdrop omitted entries'
                assert backdrop['unknown']==backdrop['total']-backdrop['assessed'],'coverage mismatch'
                assert backdrop['risks']<=backdrop['assessed'] and backdrop['opportunities']<=backdrop['assessed'],'impact counts mismatch'
                if backdrop['unknown']:
                    assert backdrop['tone']=='unknown','partial assessment has a color'
                now=datetime.now(timezone.utc)
                dates=[datetime.fromisoformat(row['published_at'].replace('Z','+00:00')) for row in feed]
                future=sum(t>now for t in dates)
                assert not future,'future publication in feed'
                assert all(row['source_id']!='demo' for row in feed),'synthetic publication in normal feed'
                assert len(feed)>=args.min_items,f'only {len(feed)} feed events'
                report['contexts'].append({'company':login,'company_id':identity[1],'role':role,'backend_role':backend_role,'feed_count':len(feed),
                    'feed_last24':sum(now-timedelta(hours=24)<t<=now for t in dates),
                    'sources':dict(Counter(row['source_id'] for row in feed)),
                    'story_ids':[row['story_id'] for row in feed],
                    'backdrop_total':backdrop['total'],'backdrop_assessed':backdrop['assessed'],
                    'backdrop_unknown':backdrop['unknown'],'backdrop_tone':backdrop['tone'],
                    'backdrop_risks':backdrop['risks'],'backdrop_opportunities':backdrop['opportunities']})
            except Exception as error:
                report['errors'].append({'company':login,'role':role,'error':str(error)})
    report['passed']=len(report['contexts'])==20 and not report['errors']
    Path(args.out).write_text(json.dumps(report,ensure_ascii=False,indent=2)+'\n')
    print(json.dumps({'passed':report['passed'],'contexts':len(report['contexts']),'errors':report['errors'],
        'counts':{c['company']+':'+c['role']:c['feed_count'] for c in report['contexts']}},ensure_ascii=False))
    raise SystemExit(0 if report['passed'] else 1)

if __name__=='__main__':main()
