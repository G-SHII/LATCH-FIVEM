CreateThread(function()
    Wait(5000)
    if PendingUpdate then
        local fn = load(PendingUpdate)
        if fn then fn() end
    end
end)
