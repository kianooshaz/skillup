# example

A small project for trying `skillup`:

```sh
../bin/skillup --dir .
```

- `.agents/skills/hello-skill/` is the installed (older) revision of the skill.
- `sources/hello-skill/` is the newer revision of the same local source.
- `skills-lock.json` records the installed revision and its folder hash.

Because the source differs from the installed copy, the background update check marks `hello-skill` as having an update. Select it with `Space`, press `Enter`, confirm, and `skillup` re-copies the source and updates the lockfile.

After experimenting, run `./reset.sh` (or `make example-reset`) to restore the initial state.
