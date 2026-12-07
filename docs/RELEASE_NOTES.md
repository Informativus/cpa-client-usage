CPA Client Usage v0.1.16 (prerelease)

This release removes the second management-key prompt and requires the companion management panel. Stock CPAMC does not support the session bridge yet, so v0.1.15 remains the stable plugin-store release.

Upgrade in order:
1. Back up the existing management.html and deploy the supplied management-client-usage.html as management.html in your CPA static directory. If maintaining a custom panel, apply cpamc-client-usage.patch to the pinned official baseline instead.
2. Install the native plugin matching your CPA server, then restart CPA and refresh the browser.
3. Sign in to CPA once and open Usage Statistics. Remembering the password is optional.

- Remove the plugin password form and all iframe-side management credential handling.
- Serve the complete document through the CPA-authenticated management route. Public dashboard navigation returns 401.
- Forward only allowed usage queries and metadata actions through the active parent session. Never include the management key in HTML, messages, URLs, plugin config, or statistics storage.
- Drop pending requests and discard old-session results when signing out or switching connections.
- Keep collection, existing SQLite history, and all six native platforms.

Management panel baseline: router-for-me/Cli-Proxy-API-Management-Center@d4c948e95278cd73f8b9f9a1d949bb43f90cdd3d. This is a companion build of the official UI, not an official upstream release. Back up your panel before replacing it. Keep management.disable-auto-update-panel enabled for a custom panel to prevent automatic replacement.

Download the archive matching your CPA server and verify all assets against checksums.txt. Do not update the plugin alone while still using the unpatched panel.
