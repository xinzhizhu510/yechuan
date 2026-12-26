export function reference(label: string, url: string, image = false) {
  const name = label
    .replace(/[\r\n]+/g, " ")
    .replace(/([\\[\]`*_~<>!=])/g, "\\$1");
  const href = url.replace(
    /[()\s<>\\]/g,
    (ch) => "%" + ch.charCodeAt(0).toString(16).padStart(2, "0"),
  );
  return (image ? "!" : "") + "[" + name + "](" + href + ")";
}
