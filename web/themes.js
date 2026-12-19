function applyTheme(value) {
  document.documentElement.dataset.theme =
    ["aurora", "sea", "apricot"][value] || "aurora";
}
