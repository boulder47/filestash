// UX-2 — a small, dependency-free Markdown → HTML renderer for the editor's
// live preview. It is deliberately a *subset* (headings, emphasis, code, lists,
// blockquotes, rules, links/images and GitHub-style tables) rather than a full
// CommonMark implementation — enough to preview notes and docs, with tables as
// the headline feature.
//
// Security: the source is a user file rendered into the DOM via innerHTML, so
// everything is HTML-escaped FIRST and raw HTML in the document is never passed
// through. Only the tags this renderer emits can appear in the output, and link
// targets are sanitised against javascript:/data:/vbscript: URLs.

function esc(s) {
    return String(s)
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;");
}

function safeUrl(u) {
    const s = String(u).trim().replace(/&amp;/g, "&");
    if (/^(javascript|data|vbscript):/i.test(s)) return "#";
    return esc(String(u).trim());
}

// inline renders span-level markdown on one line of already-raw text.
export function inline(raw) {
    let text = esc(raw);

    // protect inline code spans so their contents aren't further transformed
    const codes = [];
    text = text.replace(/`([^`]+)`/g, (m, c) => {
        codes.push(c);
        return "\u0000C" + (codes.length - 1) + "\u0000";
    });

    text = text.replace(/!\[([^\]]*)\]\(([^)\s]+)(?:\s+&quot;[^&]*&quot;)?\)/g,
        (m, alt, url) => `<img alt="${alt}" src="${safeUrl(url)}">`);
    text = text.replace(/\[([^\]]+)\]\(([^)\s]+)(?:\s+&quot;[^&]*&quot;)?\)/g,
        (m, t, url) => `<a href="${safeUrl(url)}" rel="noopener noreferrer">${t}</a>`);
    text = text.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
    text = text.replace(/__([^_]+)__/g, "<strong>$1</strong>");
    text = text.replace(/(^|[^*])\*([^*\s][^*]*)\*/g, "$1<em>$2</em>");
    text = text.replace(/(^|[^_])_([^_\s][^_]*)_/g, "$1<em>$2</em>");

    text = text.replace(/\u0000C(\d+)\u0000/g, (m, n) => `<code>${codes[+n]}</code>`);
    return text;
}

function isTableSeparator(line) {
    return /^\s*\|?\s*:?-{1,}:?\s*(\|\s*:?-{1,}:?\s*)*\|?\s*$/.test(line) && line.indexOf("-") !== -1;
}

function splitRow(line) {
    return line.replace(/^\s*\|/, "").replace(/\|\s*$/, "").split("|").map((c) => c.trim());
}

export function renderMarkdown(src) {
    const lines = String(src == null ? "" : src).replace(/\r\n?/g, "\n").split("\n");
    const out = [];
    let i = 0;

    while (i < lines.length) {
        const line = lines[i];

        // fenced code block
        const fence = line.match(/^(```|~~~)(.*)$/);
        if (fence) {
            const marker = fence[1];
            const body = [];
            i++;
            while (i < lines.length && lines[i].startsWith(marker) === false) {
                body.push(esc(lines[i]));
                i++;
            }
            i++; // closing fence (or EOF)
            out.push("<pre><code>" + body.join("\n") + "</code></pre>");
            continue;
        }

        // blank line
        if (line.trim() === "") { i++; continue; }

        // ATX heading
        const heading = line.match(/^(#{1,6})\s+(.*?)\s*#*\s*$/);
        if (heading) {
            const level = heading[1].length;
            out.push(`<h${level}>${inline(heading[2])}</h${level}>`);
            i++;
            continue;
        }

        // horizontal rule
        if (/^\s*([*_-])(\s*\1){2,}\s*$/.test(line)) { out.push("<hr>"); i++; continue; }

        // table: header row followed by a separator row
        if (line.indexOf("|") !== -1 && i + 1 < lines.length && isTableSeparator(lines[i + 1])) {
            const header = splitRow(line);
            i += 2;
            const rows = [];
            while (i < lines.length && lines[i].trim() !== "" && lines[i].indexOf("|") !== -1) {
                rows.push(splitRow(lines[i]));
                i++;
            }
            let html = "<table><thead><tr>" + header.map((c) => `<th>${inline(c)}</th>`).join("") + "</tr></thead><tbody>";
            for (const r of rows) {
                html += "<tr>" + header.map((_, idx) => `<td>${inline(r[idx] || "")}</td>`).join("") + "</tr>";
            }
            html += "</tbody></table>";
            out.push(html);
            continue;
        }

        // blockquote
        if (/^\s*>/.test(line)) {
            const body = [];
            while (i < lines.length && /^\s*>/.test(lines[i])) {
                body.push(inline(lines[i].replace(/^\s*>\s?/, "")));
                i++;
            }
            out.push("<blockquote>" + body.join("<br>") + "</blockquote>");
            continue;
        }

        // lists (flat)
        const ordered = /^\s*\d+\.\s+/.test(line);
        const unordered = /^\s*[-*+]\s+/.test(line);
        if (ordered || unordered) {
            const tag = ordered ? "ol" : "ul";
            const re = ordered ? /^\s*\d+\.\s+/ : /^\s*[-*+]\s+/;
            const items = [];
            while (i < lines.length && re.test(lines[i])) {
                items.push(`<li>${inline(lines[i].replace(re, ""))}</li>`);
                i++;
            }
            out.push(`<${tag}>${items.join("")}</${tag}>`);
            continue;
        }

        // paragraph: gather consecutive non-blank, non-structural lines
        const para = [];
        while (
            i < lines.length && lines[i].trim() !== "" &&
            /^(```|~~~|#{1,6}\s|\s*>|\s*[-*+]\s|\s*\d+\.\s)/.test(lines[i]) === false
        ) {
            para.push(inline(lines[i]));
            i++;
        }
        if (para.length) out.push("<p>" + para.join("<br>") + "</p>");
    }

    return out.join("\n");
}
