#!/usr/bin/env bash
# Ночной прогон агентов фронтенда: фундамент → экраны → финальная сборка.
#
#   scripts/ui-night/run.sh            # запуск; повторный запуск продолжает с места остановки
#   RETRY_FAILED=1 scripts/ui-night/run.sh   # заново прогнать упавшие задачи
#   .git/ui-night/prompts/run.sh       # то же, если в текущей ветке нет scripts/ui-night
#
# Работа идёт в отдельном worktree (по умолчанию ../pstu-tl-ui), основной каталог не трогается.
# Каждая задача — своя ветка от интеграционной feat/frontend-ui; после зелёных проверок
# ветка сливается в feat/frontend-ui и пушится. В конце — PR feat/frontend-ui → feat/frontend.
# Упёрлись в лимит подписки — скрипт сохраняет работу коммитом и выходит.
set -uo pipefail

PROMPTS="$(cd "$(dirname "$0")" && pwd)"
case "$PROMPTS" in  # запуск из копии: .git/ui-night/prompts/run.sh
  */.git/ui-night/prompts) UI_NIGHT_REPO="${PROMPTS%/.git/ui-night/prompts}"; UI_NIGHT_COPIED=1 ;;
esac
REPO="${UI_NIGHT_REPO:-$(git -C "$PROMPTS" rev-parse --show-toplevel)}"
WT="${UI_NIGHT_WT:-$(dirname "$REPO")/pstu-tl-ui}"
BASE=feat/frontend
INT=feat/frontend-ui
STATE="$(git -C "$REPO" rev-parse --path-format=absolute --git-common-dir)/ui-night"
mkdir -p "$STATE"

# работаем из копии в .git: основной каталог можно переключать на другие ветки, пока идёт прогон
if [ -z "${UI_NIGHT_COPIED:-}" ]; then
  rm -rf "$STATE/prompts" && cp -r "$PROMPTS" "$STATE/prompts"
  UI_NIGHT_COPIED=1 UI_NIGHT_REPO="$REPO" exec "$STATE/prompts/run.sh" "$@"
fi

# задача:модель:ветка (ветка "-" = работа прямо в $INT)
TASKS=(
  "foundation:opus:feat/frontend-foundation"
  "teachers:sonnet:feat/ui-teachers"
  "files:sonnet:feat/ui-files"
  "log:sonnet:feat/ui-log"
  "year:sonnet:feat/ui-year"
  "catalog:sonnet:feat/ui-catalog"
  "users:sonnet:feat/ui-users"
  "final:opus:-"
)

log() { echo "[$(date '+%F %T')] $*" | tee -a "$STATE/run.log"; }

hit_limit() { # $1 json, $2 stderr
  grep -qiE 'usage limit|hit your (usage )?limit|limit reached|rate_limit_error|out of usage' "$1" "$2" 2>/dev/null
}

gate() { # $1 файл вывода
  [ -f "$WT/frontend/package.json" ] || { echo "нет frontend/package.json" > "$1"; return 1; }
  (cd "$WT/frontend" && pnpm install --prefer-offline && pnpm typecheck && pnpm lint && pnpm build) > "$1" 2>&1
}

save_wip() { # $1 задача
  git -C "$WT" add -A
  git -C "$WT" diff --cached --quiet || git -C "$WT" commit -qm "wip(ui): $1 — незавершённая работа агента"
}

run_agent() { # $1 задача $2 модель $3 файл-промпт-или-текст $4 префикс логов [$5 session для --resume]
  local out="$4.json" err="$4.err"
  local args=(-p --model "$2" --permission-mode auto --output-format json)
  [ -n "${5:-}" ] && args+=(--resume "$5")
  (cd "$WT" && claude "${args[@]}" "$3") > "$out" 2> "$err"
  local rc=$?
  if hit_limit "$out" "$err"; then return 42; fi
  [ $rc -eq 0 ] && [ "$(jq -r '.is_error // false' "$out" 2>/dev/null)" != "true" ]
}

prompt_for() { # $1 задача
  local extra=""
  if [ "$1" = final ]; then
    extra=$'\n\nУпавшие задачи этой ночи: '"$(cd "$STATE" && ls *.failed 2>/dev/null | sed 's/\.failed//' | tr '\n' ' ')"$'\nФайл для описания PR: '"$STATE/pr-body.md"
  fi
  cat "$PROMPTS/common.md" "$PROMPTS/$1.md"
  printf '%s\n' "$extra"
}

# ---------- worktree ----------
if [ ! -d "$WT" ]; then
  git -C "$REPO" fetch -q origin
  if git -C "$REPO" rev-parse -q --verify "refs/heads/$INT" >/dev/null; then
    git -C "$REPO" worktree add -q "$WT" "$INT"
  else
    git -C "$REPO" worktree add -q -b "$INT" "$WT" "origin/$BASE"
  fi
  log "worktree $WT на ветке $INT"
fi

# артефакты сборки никогда не попадают в коммиты, даже если агент забыл .gitignore
EXCL="$(git -C "$WT" rev-parse --path-format=absolute --git-path info/exclude)"
mkdir -p "$(dirname "$EXCL")"
for pat in node_modules/ frontend/.shots/ frontend/dist/; do
  grep -qxF "$pat" "$EXCL" 2>/dev/null || echo "$pat" >> "$EXCL"
done

[ "${RETRY_FAILED:-0}" = 1 ] && rm -f "$STATE"/*.failed

# ---------- задачи ----------
for t in "${TASKS[@]}"; do
  IFS=: read -r name model br <<< "$t"
  [ -f "$STATE/$name.done" ] && continue
  [ -f "$STATE/$name.failed" ] && { log "$name: пропуск (упала раньше, RETRY_FAILED=1 чтобы повторить)"; continue; }
  if [ "$name" != foundation ] && [ ! -f "$STATE/foundation.done" ]; then
    log "фундамент не готов — стоп"; exit 1
  fi

  # ветка задачи
  if [ "$br" = - ]; then br="$INT"; fi
  if git -C "$WT" rev-parse -q --verify "refs/heads/$br" >/dev/null; then
    git -C "$WT" checkout -q "$br"
  else
    git -C "$WT" checkout -q "$INT" && git -C "$WT" checkout -q -b "$br"
  fi || { log "$name: не удалось переключиться на $br — стоп (см. git status в $WT)"; exit 1; }

  log "$name: старт ($model, ветка $br)"
  L="$STATE/$name.$(date +%m%d-%H%M)"
  run_agent "$name" "$model" "$(prompt_for "$name")" "$L"; rc=$?
  save_wip "$name"
  if [ $rc -eq 42 ]; then log "$name: упёрлись в лимит подписки — стоп. Работа сохранена, повторный запуск продолжит."; exit 0; fi
  if [ $rc -ne 0 ]; then log "$name: агент завершился с ошибкой ($L.err, $L.json) — стоп. Работа сохранена, повторный запуск продолжит."; exit 1; fi

  # проверки + одна попытка починки в той же сессии
  if ! gate "$L.gate.txt"; then
    log "$name: проверки красные, даю агенту починить"
    sid="$(jq -r '.session_id // empty' "$L.json" 2>/dev/null)"
    fix="Проверки упали (pnpm install/typecheck/lint/build). Хвост вывода:"$'\n'"$(tail -n 60 "$L.gate.txt")"$'\n'"Исправь и закоммить. Готово, когда все четыре команды зелёные."
    run_agent "$name" "$model" "$fix" "$L.fix" "$sid"; rc=$?
    save_wip "$name"
    if [ $rc -eq 42 ]; then log "$name: упёрлись в лимит — стоп. Повторный запуск продолжит."; exit 0; fi
    if [ $rc -ne 0 ]; then log "$name: агент завершился с ошибкой при починке — стоп. Повторный запуск продолжит."; exit 1; fi
    if ! gate "$L.gate2.txt"; then
      touch "$STATE/$name.failed"; log "$name: ПРОВАЛ, проверки так и не позеленели ($L.gate2.txt)"
      git -C "$WT" checkout -q "$INT"
      [ "$name" = foundation ] && { log "без фундамента дальше нельзя — стоп"; exit 1; }
      continue
    fi
  fi

  # слияние в интеграционную ветку
  if [ "$br" != "$INT" ]; then
    git -C "$WT" checkout -q "$INT" || { log "$name: не удалось переключиться на $INT — стоп"; exit 1; }
    if ! git -C "$WT" merge -q --no-ff "$br" -m "merge(ui): $name"; then
      git -C "$WT" merge --abort
      touch "$STATE/$name.failed"; log "$name: ПРОВАЛ, конфликт при слиянии в $INT"
      continue
    fi
  fi
  git -C "$WT" push -q -u origin "$INT" && touch "$STATE/$name.done" && log "$name: готово, слито в $INT и запушено"
done

# ---------- PR ----------
if [ -f "$STATE/final.done" ] && [ -z "$(gh pr list --head "$INT" --json number -q '.[0].number' 2>/dev/null)" ]; then
  body="$STATE/pr-body.md"; [ -s "$body" ] || echo "Ночной прогон агентов UI. Отчёт агента не найден, см. $STATE/run.log" > "$body"
  (cd "$WT" && gh pr create --base "$BASE" --head "$INT" --title "feat(ui): фронтенд по своду правил" --body-file "$body") | tee -a "$STATE/run.log"
fi
log "конец прогона"
