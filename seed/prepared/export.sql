-- Business snapshot, never a database dump. Run with psql -X -qAt.
-- This transaction only reads public-source material and prepared company-role results.
BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;
WITH contexts(company_id,user_role) AS (VALUES
 ('U_9250','ceo'),('U_9250','cfo'),('U_9250','chief_accountant'),('U_9250','procurement_head'),
 ('U_2222','owner'),('U_2222','commercial_director'),('U_2222','procurement_head'),('U_2222','foreign_trade_head'),
 ('U_102920','ceo'),('U_102920','commercial_director'),('U_102920','logistics_head'),('U_102920','hr_director'),
 ('U_26030','cfo'),('U_26030','treasurer'),('U_26030','procurement_head'),('U_26030','foreign_trade_head'),
 ('U_3263','owner'),('U_3263','cfo'),('U_3263','logistics_head'),('U_3263','hr_director')
), public_news AS (
 SELECT n.* FROM news n WHERE n.source_id NOT IN ('demo','manual') AND n.url ~ '^https?://'
 AND coalesce(n.published_at,n.fetched_at)<=now()
 AND NOT EXISTS(SELECT 1 FROM manual_events m WHERE m.news_id=n.id)
), compatible_insights AS (
 SELECT i.* FROM insights i
 JOIN company_profiles p ON p.company_id=i.company_id AND p.profile_hash=i.profile_hash
 JOIN contexts c ON c.company_id=i.company_id AND c.user_role=i.user_role
 JOIN feed_items f ON f.company_id=i.company_id AND f.user_role=i.user_role AND f.story_id=i.story_id
 LEFT JOIN agent_runs ar ON ar.id=i.agent_run_id
 JOIN public_news n ON n.id=coalesce(ar.news_id,f.news_id)
 WHERE coalesce(ar.news_id,f.news_id)=f.news_id AND trim(i.model)<>''
 AND i.model !~* 'stub|mock|demo|fallback|prefilter|(^|[/:_-])rules([/:_-]|$)'
), ranked AS (
 SELECT f.*,row_number() OVER(PARTITION BY f.company_id,f.user_role ORDER BY
 EXISTS(SELECT 1 FROM compatible_insights i WHERE i.company_id=f.company_id AND i.user_role=f.user_role AND i.story_id=f.story_id) DESC,
 f.score DESC,coalesce(n.published_at,n.fetched_at) DESC,f.story_id) AS row_number
 FROM feed_items f JOIN contexts c USING(company_id,user_role) JOIN public_news n ON n.id=f.news_id
 JOIN news_enrichment e ON e.news_id=n.id WHERE trim(coalesce(e.model,''))<>''
 AND e.model !~* 'stub|mock|demo|fallback|prefilter|(^|[/:_-])rules([/:_-]|$)'
), chosen_feed AS (SELECT * FROM ranked WHERE row_number<=20), chosen_insights AS (
 SELECT i.* FROM compatible_insights i JOIN chosen_feed f USING(company_id,user_role,story_id)
), referenced_news AS (
 SELECT DISTINCT (x.ref#>>'{}')::text AS ref FROM chosen_insights i
 CROSS JOIN LATERAL jsonb_path_query(i.payload,'$.**.sources[*]') x(ref)
), selected_news AS (
 SELECT n.* FROM public_news n WHERE n.id IN (SELECT news_id FROM chosen_feed)
 OR n.id IN (SELECT split_part(ref,':',2)::bigint FROM referenced_news WHERE ref ~ '^news:[0-9]+$')
), chosen_assessments AS (
 SELECT a.* FROM impact_assessments a JOIN chosen_feed f USING(company_id,user_role,story_id,news_id)
 JOIN company_profiles p ON p.company_id=a.company_id AND p.profile_hash=a.profile_hash
 JOIN selected_news n ON n.id=a.news_id
 WHERE a.news_hash=md5(concat_ws(chr(31),n.title,n.summary,n.body)) AND a.prompt_version='impact-v3.1'
 AND trim(a.model)<>'' AND a.model !~* 'stub|mock|demo|fallback|prefilter|(^|[/:_-])rules([/:_-]|$)'
)
SELECT jsonb_build_object(
 'schema_version',2,
 'captured_at',now(),
 'origin','existing local RSS/web corpus and previously completed real-model analyses; read-only export',
 'required_profiles',(SELECT jsonb_agg(to_jsonb(x) ORDER BY company_id) FROM (SELECT company_id,profile_hash FROM company_profiles WHERE company_id IN (SELECT company_id FROM contexts)) x),
 'contexts',(SELECT jsonb_agg(to_jsonb(c) ORDER BY company_id,user_role) FROM contexts c),
 'tables',jsonb_build_object(
  'sources',(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY id),'[]') FROM (SELECT id,name,url,kind,trust,enabled,html_card,headline_only FROM sources WHERE id IN (SELECT source_id FROM selected_news)) x),
  'stories',(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY id),'[]') FROM (SELECT id,title,first_seen_at,last_seen_at FROM stories WHERE id IN (SELECT story_id FROM selected_news)) x),
  'news',(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY id),'[]') FROM (SELECT id,source_id,guid,url,title,summary,body,published_at,fetched_at,title_simhash,story_id,status,content_scope,site,content_origin,content_status,content_reason,content_url,content_fetched_at,content_truncated,publisher_url FROM selected_news) x),
  'news_enrichment',(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY news_id),'[]') FROM (SELECT news_id,relevant,event_type,okved_sections,okved_divisions,entities,countries,currencies,commodities,factors,key_facts,importance,model,prompt_version,created_at,markets,impact FROM news_enrichment WHERE news_id IN (SELECT id FROM selected_news) AND trim(coalesce(model,''))<>'' AND model !~* 'stub|mock|demo|fallback|prefilter|(^|[/:_-])rules([/:_-]|$)') x),
  'feed_items',(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY company_id,user_role,story_id),'[]') FROM (SELECT company_id,user_role,story_id,news_id,score,score_breakdown,created_at FROM chosen_feed) x),
  'insights',(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY id),'[]') FROM (SELECT id,company_id,user_role,story_id,profile_hash,payload,validation,model,prompt_version,created_at,news_content_hash FROM chosen_insights) x),
  'impact_assessments',(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY company_id,user_role,story_id),'[]') FROM (SELECT company_id,user_role,profile_hash,story_id,news_id,news_hash,prompt_version,model,payload,created_at FROM chosen_assessments) x),
  'news_card_previews',(SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY news_id,content_hash,prompt_version),'[]') FROM (SELECT news_id,content_hash,max_chars,prompt_version,status,summary,source_snapshot,output,attempt,created_at,updated_at FROM news_card_previews WHERE news_id IN (SELECT id FROM selected_news) AND status='ready' AND output->>'model' !~* 'stub|mock|demo|fallback|prefilter|(^|[/:_-])rules([/:_-]|$)') x),
  'analytics_docs',(SELECT coalesce(jsonb_agg(to_jsonb(d) ORDER BY id),'[]') FROM analytics_docs d),
  'analytics_chunks',(SELECT coalesce(jsonb_agg(to_jsonb(c) ORDER BY id),'[]') FROM analytics_chunks c),
  'bank_forecasts',(SELECT coalesce(jsonb_agg(to_jsonb(f) ORDER BY id),'[]') FROM bank_forecasts f),
  'market_data',(SELECT coalesce(jsonb_agg(to_jsonb(m) ORDER BY indicator,date),'[]') FROM market_data m WHERE source='cbr')
 ));
COMMIT;
