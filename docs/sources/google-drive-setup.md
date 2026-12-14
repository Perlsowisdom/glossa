# Google Drive plugin: sources checked

Read on 14 December 2026 (T85g2). Public pages only, read-only: no account made, nothing signed in to, Google never contacted by Glossa's code or tests.
Each step in `plugins/googledrive/README.md` and in the plugin's setup guide rests on one of these.

| Page | What it says that the plugin relies on |
| --- | --- |
| https://developers.google.com/workspace/guides/enable-apis | Menu > APIs & Services > Library > Google Workspace > Drive API > Enable. |
| https://developers.google.com/workspace/guides/configure-oauth-consent | Menu > Google Auth platform > Branding: app name, support email, audience (user type), contact email, agree to the user data policy. Data Access > Add or Remove Scopes picks the scopes. |
| https://support.google.com/cloud/answer/15549945 | Audience > Publish app sets an External app to "In production". While it is in Testing, authorisations and refresh tokens expire seven days after consent (except for email, profile and openid only). The "unverified app" screen is Google's warning for scopes not yet through its review. |
| https://developers.google.com/identity/protocols/oauth2 | An External project with publishing status Testing gets refresh tokens that expire in 7 days. |
| https://developers.google.com/workspace/guides/create-credentials | Menu > Google Auth platform > Clients > Create Client > Application type: Desktop app > Create. |
| https://developers.google.com/workspace/drive/api/guides/manage-uploads | Multipart upload (`uploadType=multipart`, `multipart/related`: JSON metadata part, then the file) is for 5 MB or less. Resumable: POST with `uploadType=resumable` answers with a session address in the `Location` header; the whole file may go in one PUT to it. |
| https://developers.google.com/workspace/drive/api/guides/handle-errors | 403 `rateLimitExceeded` and `userRateLimitExceeded`, 429, and 5xx: retry with exponential backoff. 403 `storageQuotaExceeded`: the person's Drive is full. |
| docs/sources/online-book-hosting.md, section 2 | `drive.file` is a non-sensitive scope: only files the app made (or the person picks). |

Not confirmed from these pages, and so worded with "may" in the guide: whether Google shows the "Google hasn't verified this app" page for a personal
client that asks only for `drive.file`. The brief says to explain it; the guide says it may appear and why. Also not confirmed: that a rename updates
`modifiedTime` (the plugin sets `modifiedTime` itself when it renames).
