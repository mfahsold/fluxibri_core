package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/blevesearch/bleve/v2"
	"github.com/gofiber/fiber/v2"

	"github.com/mfahsold/llm_local/pkg/docs"
	"github.com/mfahsold/llm_local/pkg/metrics"
	"github.com/mfahsold/llm_local/pkg/portutil"
)

func RunE() error {
	envPort := os.Getenv("DOC_PORT")
	port := flag.String("port", "8090", "listen port")
	index := flag.String("index", "docs_index.json", "path to docs_index.json")
	order := flag.String("nav-order", "docs/nav_order.yml", "navigation order YAML")
	searchPath := flag.String("search", "search_index.json", "path to search_index.json")
	tpl := flag.String("template", "docs/internal_docs.html", "HTML template")
	flag.Parse()
	metrics.Start()

	if envPort != "" {
		*port = envPort
	}
	p, err := strconv.Atoi(*port)
	if err == nil && !portutil.IsFree(p) {
		newPort := portutil.FindFree()
		log.Printf("port %d busy, using %d", p, newPort)
		*port = strconv.Itoa(newPort)
	}

	nav, docsMap, first, err := docs.LoadContent(*index, *order)
	if err != nil {
		return fmt.Errorf("load docs: %w", err)
	}
	searchEntries, err := docs.LoadSearch(*searchPath)
	if err != nil {
		return fmt.Errorf("load search index: %w", err)
	}
	html, err := os.ReadFile(*tpl)
	if err != nil {
		return fmt.Errorf("read template: %w", err)
	}
	base := strings.Replace(string(html), "{{nav}}", nav, 1)
	base = strings.Replace(base, "{{home}}", "/doc/"+first, 1)

	mapping := bleve.NewIndexMapping()
	idx, err := bleve.NewMemOnly(mapping)
	if err != nil {
		return fmt.Errorf("index: %w", err)
	}
	searchMap := make(map[string]docs.SearchEntry, len(searchEntries))
	for _, e := range searchEntries {
		_ = idx.Index(e.Slug, e)
		searchMap[e.Slug] = e
	}

	app := fiber.New()
	app.Static("/assets", filepath.Join("docs", "assets"))

	app.Get("/search", func(c *fiber.Ctx) error {
		q := strings.TrimSpace(c.Query("q"))
		if q == "" {
			return c.JSON([]docs.SearchEntry{})
		}
		query := bleve.NewMatchQuery(strings.ToLower(q))
		req := bleve.NewSearchRequest(query)
		req.Size = 20
		res, err := idx.Search(req)
		if err != nil {
			return err
		}
		out := make([]docs.SearchEntry, 0, len(res.Hits))
		for _, hit := range res.Hits {
			if e, ok := searchMap[hit.ID]; ok {
				out = append(out, e)
			}
		}
		return c.JSON(out)
	})

	app.Get("/", func(c *fiber.Ctx) error {
		return c.Redirect("/doc/"+first, fiber.StatusFound)
	})

	app.Get("/doc/:slug", func(c *fiber.Ctx) error {
		slug := c.Params("slug")
		d, ok := docsMap[slug]
		if !ok {
			return c.Status(fiber.StatusNotFound).SendString("not found")
		}
		content := strings.Replace(base, "{{breadcrumb}}", d.Breadcrumb, 1)
		content = strings.Replace(content, "{{content}}", "<h2>"+d.Title+"</h2>"+d.HTML, 1)
		c.Type("html")
		return c.SendString(content)
	})

	log.Printf("internal docs at http://localhost:%s", *port)
	if err := app.Listen(":" + *port); err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	return nil
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
