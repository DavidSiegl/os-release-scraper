package main

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"
)

// Release represents the information about a software release
type Release struct {
	ProjectName   string
	NormalizedVer string
	SourceURL     string
}

// NormalizeVersion extracts digits from a version string
func NormalizeVersion(v string) string {
	// Specialized cleanup for some projects
	v = strings.TrimPrefix(v, "go")
	v = strings.TrimPrefix(v, "REL_")
	v = strings.TrimPrefix(v, "r")
	v = strings.TrimPrefix(v, "v")

	re := regexp.MustCompile(`[0-9]+\.[0-9]+(\.[0-9]+)?`)
	match := re.FindString(v)
	
	if match == "" {
		return v
	}
	return match
}

// ScrapeGo scrapes Go's release page
func ScrapeGo() (*Release, error) {
	url := "https://go.dev/doc/devel/release"
	res, err := http.Get(url)
	if err != nil { return nil, err }
	defer res.Body.Close()

	doc, _ := goquery.NewDocumentFromReader(res.Body)
	var ver string
	doc.Find("h2").EachWithBreak(func(i int, s *goquery.Selection) bool {
		text := strings.TrimSpace(s.Text())
		if strings.HasPrefix(text, "go") {
			ver = text
			return false
		}
		return true
	})

	return &Release{"Go", NormalizeVersion(ver), url}, nil
}

// ScrapePython scrapes Python's download page
func ScrapePython() (*Release, error) {
	url := "https://www.python.org/downloads/"
	res, err := http.Get(url)
	if err != nil { return nil, err }
	defer res.Body.Close()

	doc, _ := goquery.NewDocumentFromReader(res.Body)
	text := doc.Find(".download-os a.button").First().Text()
	if text == "" {
		text = doc.Find("a.button").FilterFunction(func(i int, s *goquery.Selection) bool {
			return strings.Contains(s.Text(), "Download Python")
		}).First().Text()
	}
	
	ver := strings.Replace(text, "Download Python ", "", 1)
	return &Release{"Python", NormalizeVersion(ver), url}, nil
}

// ScrapePostgres scrapes PostgreSQL's homepage news
func ScrapePostgres() (*Release, error) {
	url := "https://www.postgresql.org/"
	res, err := http.Get(url)
	if err != nil { return nil, err }
	defer res.Body.Close()

	doc, _ := goquery.NewDocumentFromReader(res.Body)
	var text string
	// Look for the news header containing "PostgreSQL X.Y Released"
	doc.Find("a[href*='/about/news/']").EachWithBreak(func(i int, s *goquery.Selection) bool {
		t := s.Text()
		if strings.Contains(t, "PostgreSQL") && strings.Contains(t, "Released") {
			text = t
			return false
		}
		return true
	})

	return &Release{"PostgreSQL", NormalizeVersion(text), url + "docs/current/release.html"}, nil
}

// ScrapeMongoDB scrapes MongoDB's release notes
func ScrapeMongoDB() (*Release, error) {
	url := "https://www.mongodb.com/docs/manual/release-notes/"
	res, err := http.Get(url)
	if err != nil { return nil, err }
	defer res.Body.Close()

	doc, _ := goquery.NewDocumentFromReader(res.Body)
	var ver string
	// The current stable release series is often in a paragraph after a header
	doc.Find("h2:contains('Current Stable Release') + p").Each(func(i int, s *goquery.Selection) {
		text := s.Text()
		re := regexp.MustCompile(`[0-9]+\.[0-9]+`)
		ver = re.FindString(text)
	})
	
	if ver == "" {
		// Fallback: look for the first release notes link
		doc.Find("a:contains('Release Notes for MongoDB')").First().Each(func(i int, s *goquery.Selection) {
			ver = s.Text()
		})
	}

	return &Release{"MongoDB", NormalizeVersion(ver), url}, nil
}

// ScrapeAnsible scrapes Ansible's docs
func ScrapeAnsible() (*Release, error) {
	url := "https://docs.ansible.com/ansible/latest/reference_appendices/release_and_maintenance.html"
	res, err := http.Get(url)
	if err != nil { return nil, err }
	defer res.Body.Close()

	doc, _ := goquery.NewDocumentFromReader(res.Body)
	var ver string
	doc.Find("table tr td").EachWithBreak(func(i int, s *goquery.Selection) bool {
		text := strings.TrimSpace(s.Text())
		if regexp.MustCompile(`^[0-9]+\.[0-9]+$`).MatchString(text) {
			ver = text
			return false
		}
		return true
	})

	return &Release{"Ansible", NormalizeVersion(ver), url}, nil
}

func main() {
	fmt.Printf("Scraping official homepages for latest versions...\n\n")

	var wg sync.WaitGroup
	results := make(chan *Release, 5)
	
	scrapingFuncs := []func() (*Release, error){
		ScrapeGo,
		ScrapePython,
		ScrapePostgres,
		ScrapeMongoDB,
		ScrapeAnsible,
	}

	for _, fn := range scrapingFuncs {
		wg.Add(1)
		go func(f func() (*Release, error)) {
			defer wg.Done()
			if rel, err := f(); err == nil {
				results <- rel
			} else {
				fmt.Printf("Scrape Error: %v\n", err)
			}
		}(fn)
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	fmt.Printf("%-15s | %-10s | %s\n", "PROJECT", "VERSION", "OFFICIAL NOTES URL")
	fmt.Println(strings.Repeat("-", 90))
	for rel := range results {
		fmt.Printf("%-15s | %-10s | %s\n", rel.ProjectName, rel.NormalizedVer, rel.SourceURL)
	}
}
