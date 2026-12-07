CPA Client Usage v0.1.17

- Remove the separate plugin password form. No management panel upgrade is required.
- Follow CPA's documented trusted resource pattern: reuse the stock panel's saved management login on the same origin. Enable Remember password at the official CPA login, then open the plugin menu.
- Refuse standalone resource navigation, logged-out sessions, mismatched server connections, and retired saved-login formats. The public static shell can load, but it cannot read statistics without CPA management authentication.
- Recheck the current session before requests and after reading responses. Clear the plugin view on logout or a connection change; do not copy credentials to plugin storage or the database.
- Preserve existing statistics, collection behavior and six-platform packaging.

Unsaved and cross-origin official sessions do not expose a readable management key. The plugin shows a CPA login notice in those cases; it never asks for a second password or makes statistics public.

Download the ZIP for your CPA server, verify checksums.txt, update the native plugin and restart CPA. Keep using your existing official management.html. The v0.1.16 panel-adapter release was canceled and is not required.
