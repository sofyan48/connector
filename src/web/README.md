# Connector admin panel

Built with Vue 3, Tailwind CSS and [shadcn-vue](https://shadcn-vue.com).

| Folder | Content |
| --- | --- |
| `app/` | Source of the panel |
| `public/` | Files that are served as they are. Plugins load `main.css`, `darktheme.css` and `script/`, so do not remove them. |
| `dist/` | Build output, not in git. `go build` embeds it into the binary. |

## Build

In `src/`, this builds the panel and then the binary with the panel in it:

```bash
make build
```

`make web` only builds the panel. Without it, `go build` still works, but the binary has no admin panel.

## Development

Start Connector (for example with `air` in the root of the repository), then run in this folder:

```bash
bun install
bun run dev
```

After the first `bun install`, `bun run dev` also works in the root of the repository.

Open http://localhost:3000. Requests to the API go to http://localhost:8000, set
`CONNECTOR_URL` to use another instance.

## Adding a page

1. Add a view in `app/views` and a route in `app/router.ts`.
2. In `app/lib/navigation.ts`, add an entry with its icon and route to a group of the side menu.

Use the components in `app/components/ui`, add more with `bunx shadcn-vue@latest add <name>`.

## Buttons

The colour of a button tells what it does. Pick the `variant` of `Button`, `ActionButton` or `IconButton` by this table:

| Variant | For |
| --- | --- |
| `default` | The main action: save, add, install |
| `outline` | Neutral actions: cancel, refresh, download |
| `info` | Ways into an item: edit, rename, details |
| `success` | Start, enable, renew, unban |
| `warning` | Stop, disable, log out users |
| `destructive` | Delete, in a dialog or as the action of a page |
| `destructive-soft` | Delete, clear or ban in a row or next to a main action |
| `ghost` | Only icons in the navigation and links back to a list |

## State

| What | Where |
| --- | --- |
| Data and settings that several pages use, such as hosts, access rules and the login | A Pinia store in `app/stores` |
| Data of one page | In that page, with `useResource`, `usePagedList` or `usePolling` |
| Forms, open dialogs, search fields | `ref` and `reactive` in the component |

Rules for a store:

- One store per subject, named `use<Subject>Store`.
- Data of Connector comes from `sharedResource`. It is loaded when a page calls `load()`, keeps the old data
  while loading, and is forgotten on logout.
- Requests that change the data are actions of the store and load it again. The hosts store is the
  exception, its pages load their own list. Actions throw when they fail, the page shows the result with `run()`.
- Do not destructure state from a store, as it would no longer update. Use `store.name`, or `storeToRefs`.

Test stores in `tests/` with `bun run test`.
