---
title: Your own Spotify app
linkTitle: Spotify app
weight: 4
next: /docs/player
---

spot-go uses the Spotify Web API through a Spotify app, which Spotify knows by its Client ID. Spotify keeps an app in development mode, where only its owner and the few accounts on its user list can use it, unless the app belongs to an organization with at least 250,000 monthly active users. So spot-go's own app can't take every account. To use spot-go with any account, create your own Spotify app. It's free and takes a few minutes.

## Create the app

{{% steps %}}

### Open the dashboard

Open the [Spotify Developer Dashboard](https://developer.spotify.com/dashboard) and log in with your Spotify account. The first time, Spotify asks you to accept its Developer Terms of Service.

### Create an app

Click **Create app**. Fill in a name and a description of your choice, such as `spot-go`. Spotify shows them on the page where you log in. The website can stay empty.

### Add the redirect URI

Under **Redirect URIs**, add this exactly, and click **Add**:

```
http://127.0.0.1:10888/callback
```

Spotify doesn't take `localhost` in place of `127.0.0.1`.

### Pick the Web API

Where Spotify asks which APIs or SDKs you plan to use, select **Web API**. Accept the terms and click **Save**.

### Copy the Client ID

Copy the **Client ID** from the app's page. spot-go doesn't need the client secret: it logs in with PKCE, which has none.

{{% /steps %}}

## Log in with it

When spot-go asks you to log in, it asks for the Client ID: paste it and press `enter`. spot-go saves it with the login, in `settings.json` in its config folder (`~/Library/Application Support/spot-go` on macOS, `~/.config/spot-go` on Linux), and logs in with it from then on. Leave the Client ID empty to log in with spot-go's own app. Other users of the same computer can't open the config folder or `settings.json`, since the login is in them.

The `SPOT_GO_CLIENT_ID` environment variable sets the Client ID too, in place of the one you type or saved:

```bash
SPOT_GO_CLIENT_ID=0123456789abcdef0123456789abcdef spot-go
```

spot-go asks for the Client ID only when it needs a new login: on the first run, after an update that needs more Spotify permissions, and when Spotify no longer takes the login it saved. To switch to another app later, run spot-go once with `SPOT_GO_CLIENT_ID` set to that app's Client ID: spot-go asks you to log in again, and keeps the new app from then on, with or without the variable.

## Other accounts

Your own app works for the Spotify account that created it, with an empty user list. To use it with another account, add that account to the app's user list, under **User Management** in its settings, with its name and email. Apps in development mode only work for their owner and up to 5 accounts added to their user list, and the owner needs Spotify Premium.

When Spotify refuses your account after the login, as spot-go's own app does with the accounts not on its user list, spot-go says why and lets you log in again with another Client ID.

## When the login fails

- If Spotify's page shows `client_id: Invalid`, the Client ID is wrong.
- If it shows an error about `redirect_uri`, the app doesn't have the [redirect URI](#add-the-redirect-uri) above.

Press `esc` in spot-go to type the Client ID again.

## Apps created since February 2026

Spotify gives apps created since February 2026 less of the Web API than older apps. spot-go only uses what new apps get, but Spotify no longer tells them who publishes a podcast, so Search shows podcasts without their publisher.
