# abspitch-nv

This Navidrome plugin overrides the `getSimilarSongs`, `getSimilarSongs2` and
`getSimilarArtists` endpoints to use the Absolute Pitch backend. It also implements
the SonicSimilarity capability.

## Installation

Download the `abspitch-nv.ndp` artifact from releases and put that under your plugins
dir.

You must also set this plugin as a top-priority metadata agent. If you set that
through an env variable it would something like:

```bash
ND_AGENTS=abspitch-nv,lastfm,deezer
```

## Configuration

| Option | Default | Description |
| --- | --- | --- |
| API URL | `http://localhost:8100` | Base URL of the Absolute Pitch server. |
| Minimum Similarity | `0.5` | Song recommendations below this similarity are discarded. Set to `0` to disable the filter. |
| Track Similarity Mode | `hybrid` | `hybrid` = centered cosine + hubness penalty, `centered` = centered cosine, `raw` = legacy cosine. |
| Max Songs per Artist | `0` | Caps how many results can come from one artist. `0` disables the cap. |
| Diversify Results | `false` | Uses MMR to spread results across the library. |
| Duplicate Threshold | `0.995` | Removes audio near-duplicates above this centered-cosine similarity. `0` disables it. |

The plugin passes these values to the server as `min_similarity`, `mode`,
`artist_cap`, `diversify`, and `duplicate_threshold`. It still filters results
client-side, so it keeps working with older Absolute Pitch servers that only
return `distance`.

Older plugin versions treated the similarity threshold as an *exclusion* for
tracks above the value. It is now a **minimum**: tracks below it are dropped.
