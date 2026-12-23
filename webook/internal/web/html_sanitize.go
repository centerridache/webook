package web

import (
	"bytes"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var allowedRichTextTags = map[string]bool{
	"p": true, "br": true, "hr": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"strong": true, "b": true, "em": true, "i": true, "u": true, "s": true, "del": true, "strike": true,
	"sub": true, "sup": true, "mark": true,
	"blockquote": true, "pre": true, "code": true,
	"ul": true, "ol": true, "li": true,
	"table": true, "thead": true, "tbody": true, "tfoot": true, "tr": true, "th": true, "td": true,
	"a": true, "img": true, "span": true, "div": true,
}

var droppedSubtreeTags = map[string]bool{
	"script": true, "style": true, "iframe": true, "object": true,
	"embed": true, "svg": true, "math": true, "form": true,
	"meta": true, "link": true, "base": true, "noscript": true, "template": true,
}

var allowedCommonAttrs = map[string]bool{
	"class": true,
	"align": true,
}

var allowedTagAttrs = map[string]map[string]bool{
	"a":   {"href": true, "title": true, "target": true, "rel": true},
	"img": {"src": true, "alt": true, "title": true, "width": true, "height": true},
	"th":  {"colspan": true, "rowspan": true, "width": true},
	"td":  {"colspan": true, "rowspan": true, "width": true},
}

// sanitizeArticleHTML 使用白名单解析并清洗富文本 HTML（兼容 WangEditor 输出），阻断存储型 XSS。
func sanitizeArticleHTML(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	ctxNode := &html.Node{
		Type:     html.ElementNode,
		DataAtom: atom.Div,
		Data:     "div",
	}
	nodes, err := html.ParseFragment(strings.NewReader(raw), ctxNode)
	if err != nil {
		return html.EscapeString(raw)
	}
	var buf bytes.Buffer
	for _, n := range nodes {
		renderSanitizedNode(&buf, n)
	}
	return buf.String()
}

func renderSanitizedNode(buf *bytes.Buffer, n *html.Node) {
	switch n.Type {
	case html.TextNode:
		buf.WriteString(html.EscapeString(n.Data))
	case html.ElementNode:
		tag := strings.ToLower(n.Data)
		if droppedSubtreeTags[tag] {
			return
		}
		if !allowedRichTextTags[tag] {
			// 非白名单容器标签：剥离标签本身，保留内部安全文本/子节点
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				renderSanitizedNode(buf, c)
			}
			return
		}
		cleanNode := &html.Node{
			Type:     html.ElementNode,
			DataAtom: n.DataAtom,
			Data:     tag,
			Attr:     sanitizeAttributes(tag, n.Attr),
		}
		if tag == "br" || tag == "hr" || tag == "img" {
			_ = html.Render(buf, cleanNode)
			return
		}
		// 写入起始标签
		var tmp bytes.Buffer
		_ = html.Render(&tmp, cleanNode)
		rendered := tmp.String()
		closeTag := "</" + tag + ">"
		openTag := strings.TrimSuffix(rendered, closeTag)
		buf.WriteString(openTag)
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			renderSanitizedNode(buf, c)
		}
		buf.WriteString(closeTag)
	default:
		// 忽略注释、DOCTYPE 等节点
	}
}

func sanitizeAttributes(tag string, attrs []html.Attribute) []html.Attribute {
	var out []html.Attribute
	hasTargetBlank := false
	for _, a := range attrs {
		key := strings.ToLower(strings.TrimSpace(a.Key))
		if key == "" || strings.HasPrefix(key, "on") {
			continue
		}
		val := strings.TrimSpace(a.Val)
		if key == "style" {
			safeStyle := sanitizeInlineStyle(val)
			if safeStyle != "" {
				out = append(out, html.Attribute{Key: "style", Val: safeStyle})
			}
			continue
		}
		if !allowedCommonAttrs[key] && !allowedTagAttrs[tag][key] {
			continue
		}
		if tag == "a" && key == "href" {
			if !isSafeLinkURL(val) {
				continue
			}
		}
		if tag == "a" && key == "target" {
			if val != "_blank" && val != "_self" {
				continue
			}
			if val == "_blank" {
				hasTargetBlank = true
			}
		}
		if tag == "a" && key == "rel" {
			continue
		}
		if tag == "img" && key == "src" {
			if !isSafeImageSrc(val) {
				continue
			}
		}
		out = append(out, html.Attribute{Key: key, Val: val})
	}
	if tag == "a" && hasTargetBlank {
		out = append(out, html.Attribute{Key: "rel", Val: "noopener noreferrer"})
	}
	return out
}

func isSafeLinkURL(raw string) bool {
	lower := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(raw), " ", ""))
	if lower == "" {
		return false
	}
	return strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") ||
		strings.HasPrefix(lower, "/") ||
		strings.HasPrefix(lower, "#")
}

func isSafeImageSrc(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "/") {
		return true
	}
	// 允许 WangEditor 本地上传生成的非 SVG 位图 Data URL（排除 image/svg+xml 以防内嵌脚本）
	for _, prefix := range []string{
		"data:image/png;base64,",
		"data:image/jpeg;base64,",
		"data:image/jpg;base64,",
		"data:image/gif;base64,",
		"data:image/webp;base64,",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

var allowedCSSProps = map[string]bool{
	"color":            true,
	"background-color": true,
	"text-align":       true,
	"font-size":        true,
	"font-weight":      true,
	"font-style":       true,
	"text-decoration":  true,
	"text-indent":      true,
	"line-height":      true,
	"width":            true,
	"max-width":        true,
	"height":           true,
}

func sanitizeInlineStyle(style string) string {
	parts := strings.Split(style, ";")
	var safe []string
	for _, p := range parts {
		kv := strings.SplitN(p, ":", 2)
		if len(kv) != 2 {
			continue
		}
		prop := strings.ToLower(strings.TrimSpace(kv[0]))
		val := strings.TrimSpace(kv[1])
		valLower := strings.ToLower(val)
		if strings.Contains(valLower, "expression") || strings.Contains(valLower, "javascript:") || strings.Contains(valLower, "url(") {
			continue
		}
		if allowedCSSProps[prop] && val != "" && !strings.ContainsAny(val, `<>"'\`) {
			safe = append(safe, prop+": "+val)
		}
	}
	return strings.Join(safe, "; ")
}
