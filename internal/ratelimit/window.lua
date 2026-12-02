-- One key per normalized identity. Zero means admitted, positive means wait (ms).
local ttl = redis.call('PTTL', KEYS[1])
if ttl == -2 then
  redis.call('SET', KEYS[1], 1, 'PX', ARGV[2])
  return 0
end
if ttl == -1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[2])
  ttl = tonumber(ARGV[2])
end
local count = tonumber(redis.call('GET', KEYS[1]))
if not count or count < 1 or count ~= math.floor(count) then
  return redis.error_reply('invalid login counter')
end
if count >= tonumber(ARGV[1]) then
  return math.max(1, ttl)
end
redis.call('INCR', KEYS[1])
return 0
