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
npm install
npm run dev
```

Open http://localhost:5173. Requests to the API go to http://localhost:8000, set
`CONNECTOR_URL` to use another instance.

## Adding a page

1. Add a view in `app/views` and a route in `app/router.ts`.
2. In `app/lib/navigation.ts`, add an entry with its icon and route to a group of the side menu.

Use the components in `app/components/ui`, add more with `npx shadcn-vue@latest add <name>`.
