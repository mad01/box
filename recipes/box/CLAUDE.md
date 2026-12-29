# `box` recipe

Builds and installs the `box` CLI from this repo. A machine's ralph config
names this repo as a source:

```toml
[[recipe_sources]]
name = "box"
url = "https://github.com/mad01/box.git"
ref = "main"
update = true
```

The source name must stay `box`: the package's `working_dir` is built from it.

The recipe installs the binary only. It does not touch the Rex config: that is
`box rex install`, or `box rex lua` for a config kept in git.
