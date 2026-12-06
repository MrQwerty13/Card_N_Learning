# 01. Внешний вид (Блок 3 ТЗ) — клиент
Сейчас есть только светлая/тёмная тема (`data-theme`, кнопка 🌓).
Сделать:
- Шрифты через `data-font` на `<html>`: system, rounded (ui-rounded, Nunito), serif (Georgia, Palatino), mono (JetBrains Mono, Fira Code, Courier New), hand (Caveat, Comic Sans MS), display (Inter, Montserrat).
- Темы: добавить «Сепия» (фон #f4ecd8, карточки #fdf9ee, текст #3b3228) и «OLED» (фон #000, карточки #121214).
- Скругление `--radius`: 8px / 20px (по умолчанию) / 30px. Размер шрифта карточек: 100% / 120%.
- Экран «Оформление» с этими настройками, значения в localStorage.
- Free: только светлая/тёмная и system. Остальное — PRO (🔒 → `needPro()`); проверка `isPro()` на клиенте достаточна, это косметика.
Готово, когда: все варианты переключаются и сохраняются после перезагрузки; Free видит замки.
