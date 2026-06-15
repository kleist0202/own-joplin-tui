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
 Ready                tab/←→ focus · ↑↓ move · enter open · e edit · r refresh · q quit
```

## Wymagania

- Go 1.18+
- Joplin Desktop z włączoną usługą **Web Clipper**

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
| `r`                | odśwież notatniki i notatki                        |
| `q` / `ctrl+c`     | wyjście                                            |

Po wyjściu z edytora, jeśli treść się zmieniła, notatka jest zapisywana w
Joplinie (`PUT /notes/:id`), a lista notatek odświeżana.
