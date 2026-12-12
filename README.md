# Mixcloud for cliamp

Install this standalone WebAssembly provider with a cliamp build that supports external Wasm providers. The repository includes `mixcloud.wasm`.

You install plugins at your own risk. Review the source and permissions before you approve a plugin.

```sh
cliamp plugins install cliamp/provider-mixcloud
cliamp setup mixcloud
cliamp --provider mixcloud
```

Install `yt-dlp` on the player host. Browse shows and creators, search genres and save favorites. Configure an optional username or OAuth access token for account views. Separate favorite `styles` with commas. The browser-only New Shows feed is unavailable.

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

## Build and test

Use Go 1.26.11 and the cliamp CLI. `plugin.json` declares settings and permissions. The build embeds `setup.json` with the form hints and rules. The SDK and service code are in this repository. The build does not need a cliamp checkout.

```sh
make check
cliamp plugins install ./mixcloud.wasm
```

The unit tests use local fixtures and no personal account. To update an installation from GitHub, run `cliamp plugins update mixcloud`.

## License

The source derives from the cliamp provider. See [LICENSE](LICENSE).
