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
