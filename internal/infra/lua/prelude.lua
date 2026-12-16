-- 自動操作スクリプト（Lua）の前に読み込む。press・idle・wait_until・wait_until_stable を Lua で定義する。
-- フレームを進めるのは coroutine.yield（Go 側の Program.Next が受け取る）だけで、スクリプトからは coroutine を隠す。
local co_create, co_resume, co_status, co_yield = coroutine.create, coroutine.resume, coroutine.status, coroutine.yield
local mask, check_frames, has_screen = __mask, __check_frames, __has_screen
local floor = math.floor
coroutine, __mask, __check_frames, __has_screen = nil, nil, nil, nil

-- must は、Go の確かめる関数が返した誤り（nil と文）を、press などを呼んだスクリプトの行のエラーにする。
-- gopher-lua の error の level は、標準の Lua より 1 つ深く数える（level 2 がエラーを出した関数の中の行になる）。
-- そのため、スクリプトから直接呼ばれる関数（press・idle・wait_until など）の中から呼ぶ must は 4、それらの関数が直接出すエラーは 3 で、スクリプトの行を指す
local function must(name, v, err)
  if v == nil then
    error(name .. ": " .. err, 4)
  end
  return v
end

function press(buttons, frames)
  local m = must("press", mask(buttons))
  for _ = 1, must("press", check_frames(frames)) do
    co_yield(m)
  end
end

function idle(frames)
  for _ = 1, must("idle", check_frames(frames)) do
    co_yield(0)
  end
end

-- wait は wait_until と wait_until_stable の本体。cond が need フレーム続けて true になるまで、最大 max_frames フレーム待つ。
-- wait の中では引数を確かめない。確かめるのは呼ぶ側の wait_until・wait_until_stable（エラーの行がスクリプトの行を指すように）
local function wait(cond, need, max_frames, action)
  local body = nil
  if action ~= nil then
    body = co_create(action)
  end
  local waited, held = 0, 0
  while true do
    if has_screen() and cond() then
      held = held + 1
      if held >= need then
        return true
      end
    else
      held = 0
    end
    if waited >= max_frames then
      return false
    end
    local m = 0
    if body ~= nil and co_status(body) ~= "dead" then
      local ok, v = co_resume(body)
      if not ok then
        error(v, 0)
      end
      if co_status(body) ~= "dead" then
        m = v
      end
    end
    co_yield(m)
    waited = waited + 1
  end
end

function wait_until(cond, max_frames, action)
  if type(cond) ~= "function" then
    error("wait_until: cond must be a function", 3)
  end
  max_frames = must("wait_until", check_frames(max_frames))
  if action ~= nil and type(action) ~= "function" then
    error("wait_until: action must be a function", 3)
  end
  return wait(cond, 1, max_frames, action)
end

function wait_until_stable(cond, frames, max_frames, action)
  if type(cond) ~= "function" then
    error("wait_until_stable: cond must be a function", 3)
  end
  if type(frames) ~= "number" or frames < 1 or frames ~= floor(frames) then
    error("wait_until_stable: frames must be an integer of 1 or more", 3)
  end
  max_frames = must("wait_until_stable", check_frames(max_frames))
  if action ~= nil and type(action) ~= "function" then
    error("wait_until_stable: action must be a function", 3)
  end
  return wait(cond, frames, max_frames, action)
end
