package redis

import goredis "github.com/redis/go-redis/v9"

var (
	holdReserveScript = goredis.NewScript(`
local available = redis.call('GET', KEYS[1])
if not available then
  return -1
end
local avail = tonumber(available)
local estimated = tonumber(ARGV[1])
local limit = tonumber(ARGV[2])
if avail < 0 then
  return -2
end
if avail + limit < estimated then
  return -3
end
redis.call('DECRBY', KEYS[1], ARGV[1])
redis.call('EXPIRE', KEYS[1], ARGV[4])
redis.call('SET', KEYS[2], ARGV[1], 'EX', ARGV[3])
return 0
`)

	holdSettleScript = goredis.NewScript(`
local held = redis.call('GET', KEYS[2])
if not held then
  return 0
end
if redis.call('EXISTS', KEYS[1]) == 1 then
  local delta = tonumber(held) - tonumber(ARGV[1])
  if delta ~= 0 then
    redis.call('INCRBY', KEYS[1], delta)
  end
  redis.call('EXPIRE', KEYS[1], ARGV[2])
end
redis.call('DEL', KEYS[2])
return 0
`)

	holdReleaseScript = goredis.NewScript(`
local held = redis.call('GET', KEYS[2])
if not held then
  return 0
end
if redis.call('EXISTS', KEYS[1]) == 1 then
  redis.call('INCRBY', KEYS[1], held)
  redis.call('EXPIRE', KEYS[1], ARGV[1])
end
redis.call('DEL', KEYS[2])
return 0
`)

	walletAdjustScript = goredis.NewScript(`
local ok = redis.call('SET', KEYS[2], '1', 'EX', ARGV[3], 'NX')
if not ok then
  return 0
end
if redis.call('EXISTS', KEYS[1]) == 1 then
  redis.call('INCRBY', KEYS[1], ARGV[1])
  redis.call('EXPIRE', KEYS[1], ARGV[2])
end
return 1
`)
)
