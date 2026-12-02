package main

import (
	"flag"
	"fmt"
	"html"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mmcdole/gofeed"
)

const (
	defaultFeedURL = "https://go.dev/blog/feed.atom"
	defaultWidth   = 80
	defaultHeight  = 24
)

var (
	headerStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("15")).
			Background(lipgloss.Color("62")).
			Padding(0, 1)

	cursorStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("212"))

	normalItemStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("252"))

	imgBadgeStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("214"))

	dateStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("245"))

	selectedBoxStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(lipgloss.Color("62")).
				Padding(0, 1).
				MarginTop(1)

	selectedTitleStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(lipgloss.Color("86"))

	summaryStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("250")).
			MarginTop(1)

	urlStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("39")).
			Underline(true)

	statusStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("243")).
			MarginTop(1)

	noticeStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("120"))

	errorStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("196"))
)

var (
	htmlTagRe = regexp.MustCompile(`<[^>]*>`)
	imgSrcRe  = regexp.MustCompile(`(?is)<img\b[^>]*?\bsrc\s*=\s*["']([^"']+)["']`)
)

type article struct {
	title     string
	link      string
	imageURL  string
	published string
	summary   string
}

type feedLoadedMsg struct {
	feedTitle string
	articles  []article
	err       error
}

type openBrowserMsg struct {
	target string
	err    error
}

type model struct {
	feedURL      string
	feedTitle    string
	articles     []article
	cursor       int
	scrollOffset int
	selected     *article
	notice       string
	loading      bool
	err          error
	width        int
	height       int
}

func initialModel(feedURL string) model {
	return model{
		feedURL: feedURL,
		loading: true,
		width:   defaultWidth,
		height:  defaultHeight,
	}
}

func resolveURL(baseRaw, targetRaw string) string {
	target := strings.TrimSpace(html.UnescapeString(targetRaw))
	if target == "" {
		return ""
	}
	parsedTarget, err := url.Parse(target)
	if err != nil {
		return ""
	}
	if parsedTarget.IsAbs() {
		if parsedTarget.Scheme == "http" || parsedTarget.Scheme == "https" {
			return parsedTarget.String()
		}
		return ""
	}
	base, err := url.Parse(strings.TrimSpace(baseRaw))
	if err != nil || base.Scheme == "" {
		return ""
	}
	resolved := base.ResolveReference(parsedTarget)
	if resolved.Scheme == "http" || resolved.Scheme == "https" {
		return resolved.String()
	}
	return ""
}

func extractImageURL(item *gofeed.Item) string {
	baseURL := item.Link

	if item.Image != nil && strings.TrimSpace(item.Image.URL) != "" {
		if u := resolveURL(baseURL, item.Image.URL); u != "" {
			return u
		}
	}

	for _, enc := range item.Enclosures {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(enc.Type)), "image/") {
			if u := resolveURL(baseURL, enc.URL); u != "" {
				return u
			}
		}
	}

	for _, htmlSource := range []string{item.Description, item.Content} {
		match := imgSrcRe.FindStringSubmatch(htmlSource)
		if len(match) >= 2 {
			if u := resolveURL(baseURL, match[1]); u != "" {
				return u
			}
		}
	}

	return ""
}

func openBrowserCmd(rawURL, label string) tea.Cmd {
	return func() tea.Msg {
		trimmed := strings.TrimSpace(rawURL)
		if trimmed == "" {
			return openBrowserMsg{err: fmt.Errorf("%sURLがありません", label)}
		}
		parsed, err := url.Parse(trimmed)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return openBrowserMsg{err: fmt.Errorf("不正な%sURLです: %s", label, trimmed)}
		}

		var cmd *exec.Cmd
		switch runtime.GOOS {
		case "darwin":
			cmd = exec.Command("open", parsed.String())
		case "windows":
			cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", parsed.String())
		default:
			cmd = exec.Command("xdg-open", parsed.String())
		}

		if err := cmd.Start(); err != nil {
			return openBrowserMsg{err: fmt.Errorf("ブラウザ起動に失敗しました: %w", err)}
		}
		return openBrowserMsg{target: fmt.Sprintf("%sを開きました: %s", label, parsed.String())}
	}
}

func formatPublished(item *gofeed.Item) string {
	if item.PublishedParsed != nil {
		return item.PublishedParsed.Local().Format("2006-01-02")
	}
	if item.UpdatedParsed != nil {
		return item.UpdatedParsed.Local().Format("2006-01-02")
	}
	raw := strings.TrimSpace(item.Published)
	if raw == "" {
		raw = strings.TrimSpace(item.Updated)
	}
	if len(raw) >= 10 {
		return raw[:10]
	}
	if raw != "" {
		return raw
	}
	return "---- -- --"
}

func cleanSummary(raw string) string {
	noTags := htmlTagRe.ReplaceAllString(raw, " ")
	unescaped := html.UnescapeString(noTags)
	fields := strings.Fields(unescaped)
	joined := strings.Join(fields, " ")
	if joined == "" {
		return "(概要なし)"
	}
	return joined
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes == 1 {
		return "…"
	}
	return string(runes[:maxRunes-1]) + "…"
}

func fetchFeedCmd(feedURL string) tea.Cmd {
	return func() tea.Msg {
		fp := gofeed.NewParser()
		feed, err := fp.ParseURL(feedURL)
		if err != nil {
			return feedLoadedMsg{err: err}
		}

		items := make([]article, 0, len(feed.Items))
		for _, item := range feed.Items {
			title := strings.TrimSpace(item.Title)
			if title == "" {
				title = "(タイトルなし)"
			}
			items = append(items, article{
				title:     title,
				link:      item.Link,
				imageURL:  extractImageURL(item),
				published: formatPublished(item),
				summary:   cleanSummary(item.Description),
			})
		}

		feedTitle := strings.TrimSpace(feed.Title)
		if feedTitle == "" {
			feedTitle = feedURL
		}

		return feedLoadedMsg{
			feedTitle: feedTitle,
			articles:  items,
		}
	}
}

func (m model) contentWidth() int {
	w := m.width
	if w <= 0 {
		w = defaultWidth
	}
	if w < 24 {
		return 24
	}
	return w
}

func (m model) contentHeight() int {
	h := m.height
	if h <= 0 {
		h = defaultHeight
	}
	if h < 8 {
		return 8
	}
	return h
}

func (m model) visibleListRows() int {
	h := m.contentHeight()
	reserved := 5
	if m.selected != nil {
		reserved += 11
	}
	rows := h - reserved
	if rows < 1 {
		return 1
	}
	return rows
}

func (m *model) syncScroll() {
	maxRows := m.visibleListRows()
	if len(m.articles) == 0 {
		m.cursor = 0
		m.scrollOffset = 0
		return
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.articles) {
		m.cursor = len(m.articles) - 1
	}

	if m.cursor < m.scrollOffset {
		m.scrollOffset = m.cursor
	} else if m.cursor >= m.scrollOffset+maxRows {
		m.scrollOffset = m.cursor - maxRows + 1
	}

	maxOffset := len(m.articles) - maxRows
	if maxOffset < 0 {
		maxOffset = 0
	}
	if m.scrollOffset > maxOffset {
		m.scrollOffset = maxOffset
	}
	if m.scrollOffset < 0 {
		m.scrollOffset = 0
	}
}

func (m model) currentArticle() *article {
	if m.selected != nil {
		return m.selected
	}
	if len(m.articles) > 0 && m.cursor >= 0 && m.cursor < len(m.articles) {
		picked := m.articles[m.cursor]
		return &picked
	}
	return nil
}

func (m model) Init() tea.Cmd {
	return fetchFeedCmd(m.feedURL)
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.syncScroll()
		return m, nil

	case feedLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.feedTitle = msg.feedTitle
		m.articles = msg.articles
		m.cursor = 0
		m.scrollOffset = 0
		m.selected = nil
		m.notice = ""
		m.syncScroll()
		return m, nil

	case openBrowserMsg:
		if msg.err != nil {
			m.notice = errorStyle.Render(msg.err.Error())
		} else {
			m.notice = noticeStyle.Render(msg.target)
		}
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit

		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
				m.notice = ""
				m.syncScroll()
			}

		case "down", "j":
			if m.cursor < len(m.articles)-1 {
				m.cursor++
				m.notice = ""
				m.syncScroll()
			}

		case "enter":
			if len(m.articles) > 0 && m.cursor < len(m.articles) {
				picked := m.articles[m.cursor]
				m.selected = &picked
				m.notice = ""
				m.syncScroll()
			}

		case "esc", "c":
			if m.selected != nil {
				m.selected = nil
				m.notice = ""
				m.syncScroll()
			}

		case "o":
			if cur := m.currentArticle(); cur != nil {
				return m, openBrowserCmd(cur.link, "記事")
			}

		case "i":
			if cur := m.currentArticle(); cur != nil {
				return m, openBrowserCmd(cur.imageURL, "画像")
			}

		case "r":
			m.loading = true
			m.err = nil
			m.selected = nil
			m.notice = ""
			m.scrollOffset = 0
			return m, fetchFeedCmd(m.feedURL)
		}
	}

	return m, nil
}

func (m model) View() string {
	var b strings.Builder
	w := m.contentWidth()

	if m.loading {
		b.WriteString(cursorStyle.Render("フィードを読み込み中...") + "\n")
		b.WriteString(statusStyle.Width(w).Render("q: 終了") + "\n")
		return b.String()
	}

	if m.err != nil {
		b.WriteString(errorStyle.Width(w).Render(fmt.Sprintf("読み込みエラー: %v", m.err)) + "\n")
		b.WriteString(statusStyle.Width(w).Render("r: 再試行  q: 終了") + "\n")
		return b.String()
	}

	b.WriteString(headerStyle.MaxWidth(w).Render(m.feedTitle) + "\n\n")

	if len(m.articles) == 0 {
		b.WriteString(statusStyle.Width(w).Render("記事が見つかりませんでした。") + "\n")
	} else {
		maxRows := m.visibleListRows()
		start := m.scrollOffset
		if start < 0 {
			start = 0
		}
		if start >= len(m.articles) {
			start = len(m.articles) - 1
		}
		end := start + maxRows
		if end > len(m.articles) {
			end = len(m.articles)
		}

		for i := start; i < end; i++ {
			item := m.articles[i]
			badge := ""
			badgeRunes := 0
			if item.imageURL != "" {
				badge = " " + imgBadgeStyle.Render("[IMG]")
				badgeRunes = 6
			}
			dateSuffix := " [2006-01-02]"
			maxTitleRunes := w - 2 - len(dateSuffix) - badgeRunes - 2
			if maxTitleRunes < 8 {
				maxTitleRunes = 8
			}

			shortTitle := truncateRunes(item.title, maxTitleRunes)
			datePart := dateStyle.Render(" [" + item.published + "]")
			if i == m.cursor {
				b.WriteString(cursorStyle.Render("▸ "+shortTitle) + badge + datePart + "\n")
			} else {
				b.WriteString(normalItemStyle.Render("  "+shortTitle) + badge + datePart + "\n")
			}
		}

		if len(m.articles) > maxRows {
			posInfo := fmt.Sprintf("(%d-%d / %d)", start+1, end, len(m.articles))
			b.WriteString(dateStyle.Render(posInfo) + "\n")
		}
	}

	if m.selected != nil {
		innerWidth := w - 4
		if innerWidth < 16 {
			innerWidth = 16
		}

		maxSummaryRunes := innerWidth * 3
		if maxSummaryRunes < 80 {
			maxSummaryRunes = 80
		}
		summaryText := truncateRunes(m.selected.summary, maxSummaryRunes)

		imgLine := "画像: なし"
		if m.selected.imageURL != "" {
			imgLine = "画像: " + urlStyle.Width(innerWidth-6).Render(m.selected.imageURL)
		}

		detail := selectedTitleStyle.Width(innerWidth).Render(m.selected.title) + "\n" +
			dateStyle.Render("公開日: "+m.selected.published) + "\n" +
			summaryStyle.Width(innerWidth).Render(summaryText) + "\n" +
			urlStyle.Width(innerWidth).Render(m.selected.link) + "\n" +
			imgLine

		b.WriteString(selectedBoxStyle.Width(w).Render(detail) + "\n")
	}

	if m.notice != "" {
		b.WriteString(m.notice + "\n")
	}

	b.WriteString(statusStyle.Width(w).Render("j/k: 移動  Enter: 詳細  Esc: 閉じる  o: 記事を開く  i: 画像を開く  r: 更新  q: 終了") + "\n")
	return b.String()
}

func main() {
	_ = time.Local
	var feedURL string
	flag.StringVar(&feedURL, "u", "", "取得するRSS/AtomフィードのURL")
	flag.StringVar(&feedURL, "url", "", "取得するRSS/AtomフィードのURL")
	flag.Parse()

	if strings.TrimSpace(feedURL) == "" && flag.NArg() > 0 {
		feedURL = flag.Arg(0)
	}
	if strings.TrimSpace(feedURL) == "" {
		feedURL = defaultFeedURL
	}

	p := tea.NewProgram(initialModel(feedURL), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "実行エラー: %v\n", err)
		os.Exit(1)
	}
}