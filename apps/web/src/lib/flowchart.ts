import {
  parseMermaid,
  renderMermaidSVG,
  type DiagramColors,
} from "beautiful-mermaid";

// 只接受静态流程图。图形由应用主题配色，不执行图内的链接、配置和自定义样式。
export function flowchartSVG(source: string, colors?: DiagramColors) {
  if (source.length > 16384 || /%%\{|&#|&\w+;/.test(source)) return;
  const lines = source
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line && !line.startsWith("%%"));
  if (
    lines.length > 200 ||
    !/^(?:flowchart|graph)\s+(TD|TB|LR|BT|RL)\s*;?$/i.test(lines[0] ?? "") ||
    lines.some(
      (line) =>
        /^(?:click|href|style|classDef|linkStyle|class)\s/i.test(line) ||
        /(?:-->|==>|-\.->|---)(?:\|[^|]*\|)?\s*;?$/.test(line) ||
        /<\/?[a-z]/i.test(line.replace(/<br\s*\/?>/gi, "")),
    )
  )
    return;
  const text = lines.map((line) => line.replace(/;$/, "")).join("\n");
  const graph = parseMermaid(text);
  if (
    !graph.nodes.size ||
    graph.nodes.size > 100 ||
    graph.edges.length > 200 ||
    graph.classDefs.size ||
    graph.nodeStyles.size ||
    graph.linkStyles.size
  )
    return;
  // 去除库默认的字体引用。结果只交给 img 解码，绝不把 SVG 插入页面 DOM。
  const svg = renderMermaidSVG(text, {
    ...colors,
    padding: 24,
    interactive: false,
  }).replace(/@import\s+url\([^)]*\);/gi, "");
  if (
    /<(?:script|foreignObject|image|a|use)\b|\s(?:on\w+|(?:xlink:)?href)\s*=|@import|url\((?!#)/i.test(
      svg,
    )
  )
    return;
  return svg;
}
