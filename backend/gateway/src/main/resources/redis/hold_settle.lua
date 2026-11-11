local held = redis.call('GET', KEYS[2])
if not held then
  return 0
end
local available = redis.call('GET', KEYS[1])
if not available then
  return -1
end
redis.call('INCRBY', KEYS[1], held)
redis.call('DECRBY', KEYS[1], ARGV[1])
redis.call('EXPIRE', KEYS[1], ARGV[2])
redis.call('DEL', KEYS[2])
return 0
