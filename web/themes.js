function applyTheme(value) {
  const root = document.documentElement;
  root.dataset.theme = ["aurora", "sea", "apricot"][value] || "aurora";
  root.classList.toggle("dark", root.dataset.theme === "aurora");
}
