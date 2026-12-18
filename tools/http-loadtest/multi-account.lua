-- 由server_multi.py传递临时令牌文件；这里不包含实际账号或凭据。
local threads = {}

function setup(thread)
    thread:set("worker_index", #threads)
    threads[#threads + 1] = thread
end

function init(args)
    local tokens = {}
    for line in io.lines(assert(os.getenv("BAIYUN_HTTP_TOKEN_FILE"))) do
        tokens[#tokens + 1] = line
    end
    assert(#tokens >= 2, "account pool unavailable")
    requests = {}
    for i, token in ipairs(tokens) do
        requests[i] = wrk.format("GET", nil, {
            ["Authorization"] = "Bearer " .. token,
            ["Accept"] = "application/json",
            ["Cache-Control"] = "no-cache"
        })
    end
    next_index = worker_index % #requests
    stride = tonumber(assert(os.getenv("BAIYUN_HTTP_THREADS")))
    used = {}
    statuses = {}
end

function request()
    local i = next_index + 1
    used[i] = true
    next_index = (next_index + stride) % #requests
    return requests[i]
end

function response(status, headers, body)
    local key = tostring(status)
    statuses[key] = (statuses[key] or 0) + 1
    -- 当前线程不再使用失效身份；主程序根据报告401停止后续档位。
    if status == 401 then wrk.thread:stop() end
end

function done(summary, latency, rate)
    local covered, counts = {}, {}
    for _, thread in ipairs(threads) do
        for i in pairs(thread:get("used") or {}) do covered[i] = true end
        for code, count in pairs(thread:get("statuses") or {}) do
            counts[code] = (counts[code] or 0) + count
        end
    end
    local used_count, succeeded, responses = 0, 0, 0
    for _ in pairs(covered) do used_count = used_count + 1 end
    local status_json = {}
    for code, count in pairs(counts) do
        responses = responses + count
        if tonumber(code) >= 200 and tonumber(code) < 300 then succeeded = succeeded + count end
        status_json[#status_json + 1] = string.format('"%s":%d', code, count)
    end
    table.sort(status_json)
    local seconds = summary.duration / 1000000
    local p95 = summary.requests > 0 and latency:percentile(95) / 1000 or 0
    local p99 = summary.requests > 0 and latency:percentile(99) / 1000 or 0
    local errors = summary.errors
    local report = string.format(
        '{"elapsedSeconds":%.6f,"completed":%d,"qps":%.6f,' ..
        '"httpResponses":%d,"succeeded2xx":%d,"non2xx":%d,"httpSuccessRate":%.6f,' ..
        '"accountsUsed":%d,"p95Ms":%.6f,"p99Ms":%.6f,"bytes":%d,' ..
        '"socketErrors":{"connect":%d,"read":%d,"write":%d,"timeout":%d},' ..
        '"statuses":{%s}}',
        seconds, summary.requests, summary.requests / math.max(seconds, 0.000001),
        responses, succeeded, responses - succeeded, responses > 0 and succeeded * 100 / responses or 0,
        used_count, p95, p99, summary.bytes,
        errors.connect, errors.read, errors.write, errors.timeout, table.concat(status_json, ',')
    )
    local file = assert(io.open(assert(os.getenv("BAIYUN_HTTP_STAGE_REPORT")), "w"))
    file:write(report .. "\n")
    file:close()
    io.write(string.format('\n独立账号覆盖: %d\nHTTP 2xx: %d / %d\nP95: %.2f ms\nP99: %.2f ms\n',
        used_count, succeeded, responses, p95, p99))
end
