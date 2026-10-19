local held = redis.call('GET', KEYS[2])
if not held then
  return 0
end
redis.call('INCRBY', KEYS[1], held)
redis.call('DEL', KEYS[2])
return 0
