local idempotent = redis.call('SET', KEYS[2], '1', 'EX', ARGV[3], 'NX')
if not idempotent then
  return 0
end
if redis.call('EXISTS', KEYS[1]) == 1 then
  redis.call('INCRBY', KEYS[1], tonumber(ARGV[1]))
  redis.call('EXPIRE', KEYS[1], tonumber(ARGV[2]))
end
return 1
