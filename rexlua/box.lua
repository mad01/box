-- box.lua, written by `box rex install`. Running it again replaces this file,
-- so keep your own settings in init.lua:
--
--   local box = require("box")
--   box.setup()
--   box.action{
--     name = "todo_list", title = "todo: Show the list",
--     command = "~/bin/todo-cards",
--   }
--
-- It needs a Rex with block plugins (seen on 1.1.0-preview.2). On an older
-- Rex, or with no box program, setup returns false and a reason, the actions
-- are left out, and the rest of your config loads as before.

local M = {}

local CREATOR = "com.mad01.box"
-- Where setup looks for the program, after the folders in the server's PATH.
-- A Rex server often starts with a PATH shorter than the one of your shell.
local FOLDERS = { "/opt/homebrew/bin", "/usr/local/bin", "~/.local/bin", "~/go/bin", "~/bin", "~/code/bin" }
-- The share of the window a popup takes: x, y, width, height.
local POPUP = { 0.1, 0.1, 0.8, 0.8 }

local ready = false

local function expand(path)
  return (path:gsub("^~", os.getenv("HOME") or "~", 1))
end

local function exists(path)
  local f = io.open(path)
  if f then f:close() end
  return f ~= nil
end

local function find_program()
  for folder in (os.getenv("PATH") or ""):gmatch("[^:]+") do
    if exists(folder .. "/box") then return folder .. "/box" end
  end
  for _, folder in ipairs(FOLDERS) do
    local path = expand(folder) .. "/box"
    if exists(path) then return path end
  end
end

-- setup{ bin = "/path/to/box" } tells Rex to start box as a block plugin. bin
-- is only for a program setup does not find. Returns true, or false and why.
function M.setup(opts)
  local bin = opts and opts.bin and expand(opts.bin) or find_program()
  local why
  if not rex.plugin then
    why = "this Rex has no block plugins"
  elseif not bin or not exists(bin) then
    why = "no box program at " .. (bin or "any known place; pass bin to setup")
  end
  if why then
    rex.log("warn", "box: " .. why)
    return false, why
  end
  rex.plugin{ name = "box", command = { bin, "plugin" } }
  ready = true
  return true
end

-- A string runs in your interactive shell, with the PATH and variables your
-- terminal has. What the rc files print would be a bad card, so only the
-- command itself writes to the block. A list starts as it is.
local function argv(command)
  if type(command) == "table" then return command end
  return {
    "/bin/sh", "-c", 'exec "$0" -ic "$1" 3>&1 >/dev/null',
    os.getenv("SHELL") or "/bin/sh", "exec 1>&3 3>&-; " .. command,
  }
end

-- open(ctx, spec) shows a block and returns its id, or nil and an error. ctx
-- is what Rex hands an action's run function. spec has:
--   command  what prints the cards: a shell line, or a list with no shell
--   flavor   "list" (default), "feed", "flow" or "board"
--   where    "popup" (default) or "split", beside the pane you are in
--   options  options of the block, such as { card_style = "line" }
--   bounds   a popup's { x, y, width, height } as shares of the window
--   ratio    a split's share for the pane you are in, 0.5 by default
-- Esc closes a list in a popup, once no marks and no filter are left.
function M.open(ctx, spec)
  local flavor, popup = spec.flavor or "list", spec.where ~= "split"
  local options = {}
  if popup and flavor == "list" then options.esc_quits = true end
  for k, v in pairs(spec.options or {}) do options[k] = v end
  if spec.command then options.command = argv(spec.command) end

  local args = {
    session_id = ctx.session_id,
    focus = true,
    layout = rex.layout.block{ flavor = CREATOR .. "." .. flavor, label = spec.label or "box", options = options },
  }
  local res, err
  if popup then
    args.bounds = spec.bounds or POPUP
    res, err = rex.call("session.new_layer", args)
  else
    args.anchor_id, args.direction, args.side = ctx.block_id, spec.direction or "horizontal", "after"
    args.ratio = spec.ratio
    res, err = rex.call("session.new_split", args)
  end
  if not res then return nil, err end
  return res.block_ids and res.block_ids[1]
end

-- action(spec) adds a command to the palette that opens a block. It takes what
-- open does, and name, title, description, category and keywords for the
-- palette. Bind a key to it by its name: rex.bind("cmd+shift+t", "todo_list").
function M.action(spec)
  if not ready then return false end
  rex.action{
    name        = spec.name,
    title       = spec.title,
    description = spec.description,
    category    = spec.category or "box",
    keywords    = spec.keywords,
    run = function(ctx)
      local id, err = M.open(ctx, spec)
      if not id then error("box: " .. tostring(err), 0) end
      return { block_id = id }
    end,
  }
  return true
end

return M
