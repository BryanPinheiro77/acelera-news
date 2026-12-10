package sources

import "testing"

func TestAdmittedArticleURLs(t *testing.T) {
	source, err := Find("infoq")
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		"http://www.infoq.com/news/example", "https://infoq.com.attacker.invalid/news/fixture",
		"https://www.infoq.com@attacker.invalid/", "https://user@www.infoq.com/", "javascript:alert(1)",
		"https://www.infoq.com:444/", "//www.infoq.com/news/fixture",
	} {
		if _, err := source.ArticleURL(raw); err == nil {
			t.Errorf("accepted unadmitted URL %q", raw)
		}
	}
	got, err := source.ArticleURL("https://WWW.INFOQ.COM/news/fixture/?page=1#section")
	if err != nil || got != "https://www.infoq.com/news/fixture/?page=1" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := Find("arbitrary-source"); err == nil {
		t.Fatal("unadmitted source accepted")
	}
}
