# plg_application_office_preview

Read-only, in-browser preview of office documents by converting them to PDF on
the fly and showing the result in Filestash's built-in PDF viewer.

Covers:

- **Microsoft Office** — `.doc` `.docx` `.xls` `.xlsx` `.ppt` `.pptx` (+ `.rtf`)
- **LibreOffice / OpenDocument** — `.odt` `.ods` `.odp` `.odg` `.fodg` (Drawings)
- **Apple iWork** — `.pages` `.numbers` `.key`

iWork preview is only possible because the conversion is done by LibreOffice
(via its import filters), so this is the only built-in viewer that can show
Pages/Numbers/Keynote files.

Because it is view-only, it works on read-only storage (eg. a read-only
SMB/NAS mount) where an editing integration (OnlyOffice/Collabora) would not add
value.

## How it works

1. The admin enables the feature and points it at a
   [Gotenberg](https://gotenberg.dev) server (Gotenberg wraps LibreOffice).
2. When a supported file is opened, Filestash streams it to
   `<server>/forms/libreoffice/convert` and renders the returned PDF in an
   iframe using the native PDF viewer.

The endpoint lives under `/api/office_preview/pdf` so the Filestash auth cookie
(scoped to `/api/`) is sent on the iframe navigation.

## Configuration

Admin console → **features**, or environment variables:

| Setting | Env var | Default | Notes |
|---|---|---|---|
| `features.office_preview.enable` | `OFFICE_PREVIEW_URL` (presence enables) | off | Master toggle |
| `features.office_preview.server` | `OFFICE_PREVIEW_URL` | `http://gotenberg:3000` | Gotenberg base URL |
| `features.office_preview.tls_skip_verify` | — | off | For a self-signed conversion server |

## Running Gotenberg

```
docker run --rm -p 3000:3000 gotenberg/gotenberg:8
```

Then set the server URL to `http://gotenberg:3000` (Docker network) or
`http://127.0.0.1:3000`.

## Notes / possible follow-ups

- Conversion happens on every open; a content-hash cache would avoid repeat
  conversions of the same (stable, read-only) file.
- Fidelity is LibreOffice's rendering — good for reading, not pixel-perfect for
  complex MS Office or iWork layouts.
- Enable only one office integration at a time: if both this and the WOPI editor
  are enabled they both claim the MS Office/ODF mime types and whichever
  registers first wins.
