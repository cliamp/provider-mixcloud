# Mixcloud for cliamp

Install this standalone WebAssembly provider with a cliamp build that supports external Wasm providers. The repository includes `mixcloud.wasm`.

You install plugins at your own risk. Review the source and permissions before you approve a plugin.

```sh
cliamp plugins install cliamp/provider-mixcloud
cliamp setup mixcloud
cliamp --provider mixcloud
```

Install `yt-dlp` on the player host. Browse shows and creators, search genres and save favorites. Configure an optional username or OAuth access token for account views. Separate favorite `styles` with commas.

## Configuration

Open `cliamp setup` and select **Mixcloud** under **Provider Plugins**. Press `Ctrl+S` to save. Press `p` to open the provider or `d` to make it your startup source.

Use `[plugins.mixcloud]` in `config.toml` for ordinary settings. `cliamp setup mixcloud` puts secret values in the plugin credential store. Restart cliamp after setup.

| Key | Storage |
|---|---|
| `username` | Plugin config |
| `access_token` | Credential store |
| `styles` | Plugin config |
| `max_items` | Plugin config |
| `cookies_from` | Plugin config |

The module requests these permissions: `provider`, `http`, `credentials`, `catalog`. Inspect `plugin.json` for all features.

### Stream (New Shows)

To enable **Stream (New Shows)**:

1. Use a cliamp build with [browser-cookie HTTP support](https://github.com/bjarneo/cliamp/pull/854). Older hosts cannot load this feed.
2. Configure `username` or `access_token` to enable account views.
3. Set `cookies_from` to a browser signed in to Mixcloud, for example `firefox`.

Restart cliamp after setup, then choose **Stream (New Shows)**. The feed uses the account signed in to the browser; a username or OAuth token alone does not authenticate it. `yt-dlp` reads the browser cookies on the player host. The same `cookies_from` setting is also used for playback.

## Build and test

Use Go 1.26.11 and the cliamp CLI. `plugin.json` declares settings and permissions. The build embeds `setup.json` with the form hints and rules. The SDK and service code are in this repository. The build does not need a cliamp checkout.

```sh
make check
cliamp plugins install ./mixcloud.wasm
```

The unit tests use local fixtures and no personal account. To update an installation from GitHub, run `cliamp plugins update mixcloud`.

## Credits

Kingsley Faulkner, [@kingsleyfaulkner](https://github.com/kingsleyfaulkner), built the original Mixcloud provider in cliamp before the move to WebAssembly. See [bjarneo/cliamp#344](https://github.com/bjarneo/cliamp/pull/344) and [bjarneo/cliamp#613](https://github.com/bjarneo/cliamp/pull/613).

## License

The source derives from the cliamp provider. See [LICENSE](LICENSE).
