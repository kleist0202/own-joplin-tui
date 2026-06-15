# joplin-tui

Terminalowy klient [Joplin](https://joplinapp.org/) napisany w Go z użyciem
[Bubble Tea](https://github.com/charmbracelet/bubbletea). Trzy panele:
**Notebooks → Notes → Preview**. Notatkę można otworzyć w systemowym edytorze
(`$EDITOR`) i po zapisaniu zmiany trafiają z powrotem do Joplina.

```
┌ Notebooks ─┐┌ Notes ─────────┐┌ Moja notatka ───────────────┐
│ Inbox      ││ Spotkanie 2026 ││ # Spotkanie                  │
│ Projekty   ││ TODO           ││                              │
│ Dziennik   ││ Pomysły        ││ - punkt pierwszy             │
└────────────┘└────────────────┘└──────────────────────────────┘
 Ready      ↑↓ move · enter open · / search · n attach · y link · e edit · q quit
```

## Wymagania

- Go 1.18+
- Joplin Desktop z włączoną usługą **Web Clipper**
- (opcjonalnie) narzędzie schowka dla skrótu `y` — kopiowania linku do notatki:
  - **Linux**: `wl-clipboard` (Wayland) albo `xclip` / `xsel` (X11),
  - **macOS**: `pbcopy` (wbudowane), **Windows**: `clip` (wbudowane).

## Autoryzacja

W Joplinie włącz usługę: **Tools → Options → Web Clipper**.

### Automatycznie (zalecane)

Przy pierwszym uruchomieniu bez tokenu klient sam poprosi o dostęp:

1. wysyła `POST /auth` do Joplina,
2. w aplikacji Joplin pojawia się prośba o zgodę — kliknij **Accept**,
3. klient odpytuje `GET /auth/check` i po akceptacji zapisuje przyznany token
   do `~/.config/joplin-tui/config.json`.

Kolejne uruchomienia używają zapisanego tokenu — bez pytania.

### Ręcznie

Możesz też podać token z **Advanced options** w Web Clipperze:

```sh
export JOPLIN_TOKEN="<twój-token>"
```

lub plik `~/.config/joplin-tui/config.json`:

```json
{ "token": "<twój-token>", "host": "http://localhost:41184" }
```

`host` jest opcjonalny (domyślnie `http://localhost:41184`). Zmienne
środowiskowe `JOPLIN_TOKEN` / `JOPLIN_HOST` mają pierwszeństwo przed plikiem.

## Uruchomienie

```sh
go build -o joplin-tui .
./joplin-tui
```

## Skróty klawiszowe

| Klawisz            | Akcja                                              |
|--------------------|----------------------------------------------------|
| `tab` / `→` / `l`  | następny panel                                     |
| `shift+tab`/`←`/`h`| poprzedni panel                                    |
| `↑`/`↓` lub `k`/`j`| ruch w panelu / przewijanie podglądu               |
| `g` / `G`          | początek / koniec listy                            |
| `enter`            | wejście (notatnik → notatki → podgląd notatki)     |
| `e`                | edycja bieżącej notatki w `$EDITOR`                |
| `/`                | wyszukiwanie pełnotekstowe notatek                 |
| `n` / `N`          | (w podglądzie) następny / poprzedni załącznik      |
| `y`                | kopiuj link do zaznaczonej notatki do schowka      |
| `mb` / `mn`        | nowy notatnik / nowa notatka                       |
| `db` / `dd`        | usuń notatnik / usuń notatkę (z potwierdzeniem)    |
| `r`                | odśwież notatniki i notatki                        |
| `esc`              | wyjście z trybu wyszukiwania / anulowanie nakładki |
| `q` / `ctrl+c`     | wyjście                                            |

Po wyjściu z edytora, jeśli treść się zmieniła, notatka jest zapisywana w
Joplinie (`PUT /notes/:id`), a lista notatek odświeżana.

## Wyszukiwanie

Klawisz `/` otwiera pole wyszukiwania w stopce. Wpisz zapytanie i naciśnij
`enter` — wyniki (notatki ze wszystkich notatników) pojawią się w panelu Notes.
`esc` wraca do zwykłego przeglądania notatnika.

## Załączniki

Po otwarciu notatki w podglądzie jej załączniki pojawiają się na dole panelu.
Klawiszami `n` / `N` przewijasz zaznaczenie, a `enter` otwiera wybrany załącznik:
pliki tekstowe w `$EDITOR`, a resztę (obrazy, PDF…) w domyślnej aplikacji
systemowej (`xdg-open` / `open` / `start`).

## Linkowanie notatek

Link do innej notatki w Joplinie to markdown `[tytuł](:/ID_notatki)`. Najedź na
notatkę-cel (lub otwórz ją w podglądzie) i naciśnij `y` — gotowy link trafi do
schowka. Wklej go w `$EDITOR` podczas edycji notatki, w której chcesz odnośnik.
