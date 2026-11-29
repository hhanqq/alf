package api

import (
	"net/http/httptest"
	"testing"

	"alf/internal/mlapi"
)

func TestRSSPublisherURLForEvidenceAndResearch(t *testing.T) {
	f := newFixture(t)
	p := addResearchPublication(t, f, "rbc", "Registro Oficial")
	const key = "https://registroficial.gob.ec/registro-oficial-no-405-20"
	const link = "https://www.registroficial.gob.ec/registro-oficial-no-405-20/"
	ctx := t.Context()
	if _, err := f.pool.Exec(ctx, "UPDATE news SET url=$2, publisher_url=$3, content_url='https://example.org/after-redirect', content_origin='web' WHERE id=$1", p.news, key, link); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `WITH enriched AS (
		INSERT INTO news_enrichment(news_id) VALUES($1) RETURNING news_id
	) INSERT INTO feed_items(company_id,user_role,story_id,news_id,score,score_breakdown)
		SELECT 'C1','cfo',$2,news_id,0.8,'{}' FROM enriched`, p.news, p.story); err != nil {
		t.Fatal(err)
	}
	user := User{CompanyID: "C1", Role: "cfo"}
	feed, err := f.srv.feedItems(ctx, user, 1, feedSelection{archive: true, storyIDs: []int64{p.story}})
	if err != nil || len(feed) != 1 || feed[0].URL != link {
		t.Fatalf("feed: %+v, %v", feed, err)
	}
	n, err := f.srv.toolNews(ctx, p.news, run{CompanyID: "C1", Role: "cfo"})
	if err != nil || n.URL != link {
		t.Fatalf("evidence URL %q: %v", n.URL, err)
	}
	out, err := f.srv.toolNewsCorpus(httptest.NewRequest("GET", "/internal/tools/news_corpus", nil), run{})
	if err != nil {
		t.Fatal(err)
	}
	rows := out.(mlapi.NewsCorpus).Items
	if len(rows) != 1 || rows[0].URL != link {
		t.Fatalf("corpus: %+v", rows)
	}
	newsID, storyID, err := f.srv.corpusPublication(ctx, key)
	if err != nil || newsID != p.news || storyID != p.story {
		t.Fatalf("dedup lookup: %d %d %v", newsID, storyID, err)
	}
}
