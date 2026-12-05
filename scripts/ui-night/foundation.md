## Задача: фундамент

Ты агент фундамента. Сделай пункт 1 раздела «Процесс» в `docs/frontend/ui-rules.md` и все разделы «Фундамент: …» в `docs/frontend/screens.md`. Создай проект в `frontend/`.

Дополнительно:
- Скрипты `package.json`: `dev`, `dev:mock`, `gen:api` (генерирует из `../openapi/openapi.yaml`), `typecheck`, `lint`, `build`, `shots`.
- `shots` использует Playwright с системным браузером `/usr/bin/chromium` (`executablePath`), браузеры не скачивает. `frontend/.shots/` добавь в `.gitignore`.
- Положи маршруты-заглушки для каждого экрана из `screens.md` («Экран в работе»), чтобы вся навигация вела куда-то. Агентам экранов они нужны.
- В `docs/frontend/questions.md` создай файл с заголовком и коротким пояснением, что туда пишут.
