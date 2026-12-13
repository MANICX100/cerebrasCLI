# Initial verification

The repository started empty. There is no prior build for regression comparisons. Both executables use Go machine code without cgo. The shared HTTP and JSON paths compile directly into each target. The platform-specific shell code is selected at build time. No comparison against duplicate implementations was performed.

[Go os/exec](https://pkg.go.dev/os/exec) provides process waiting and bounded pipe cleanup on Linux without an extra dependency. Windows uses [ShellExecuteEx](https://learn.microsoft.com/windows/win32/api/shellapi/ns-shellapi-shellexecuteinfow) for the UAC request and [job objects](https://learn.microsoft.com/windows/win32/procthread/job-objects) to manage descendants. This requires the Windows bindings in golang.org/x/sys and explicit handle management.

## Local measurements

Intel Core i9-14900KS, Fedora 45, Go 1.27.4. Each iteration runs a two-response local HTTP conversation with a real shell invocation. The figures include shell startup and HTTP transfers. They exclude CLI and test harness startup, remote inference, TLS and UAC. Peak RSS from GNU time covers the test run including startup. Wine RSS does not account for every supporting process.

| Target | Time per task | Tasks/s | Allocations/task | Bytes allocated/task | Peak RSS | Release bytes |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Linux | 1.71–3.02 ms | 332–586 | 273–275 | 76,503–78,318 | 16,220 KiB | 6,811,808 |
| Windows under Wine | 43.8–44.5 ms | 22.5–22.8 | 254–257 | 66,267–70,588 | 27,620 KiB | 6,998,016 |

Linux timing varied across repetitions. Four isolated benchmark repeats ranged from 2.40 to 3.02 ms with similar allocations and no sustained increase. The cause remains unconfirmed. Wine timings do not predict native Windows speed.

```sh
make build
go test -race ./...
go test -c -o dist/test
/usr/bin/time -f '%M KiB' dist/test -test.v -test.bench=. -test.benchmem -test.benchtime=500x -test.count=3
GOOS=windows go test -c -o dist/test.exe
/usr/bin/time -f '%M KiB' wine dist/test.exe -test.v -test.bench=. -test.benchmem -test.benchtime=30x -test.count=3
```

## Resource review

Reviewed the request loop, HTTP response closure, idle connections, cancellation, command pipes, process groups, job objects, console and process handles. Tests inject HTTP errors, invalid responses, command failure and timeout. After warm-up, 60 Linux commands per pass left six descriptors and no increase in goroutines. Wine reported zero handles before and after, so its handle measurement is inconclusive. CI repeats these checks on both host platforms.

The audit remains incomplete for live service behavior, interactive elevation, forced shutdown, detached processes that leave a Linux process group and long-running workloads. No valid service key was available. No project license was supplied.

[Native CI](https://github.com/MANICX100/cerebrasCLI/actions/runs/49130555655) repeated the tests three times. Linux stayed at eight descriptors. Windows rose from 123 to 129 handles over the first 60 commands and held at 129 for the next 120. Subsequent passes held at 131 each. Both hosts had two goroutines at each sample. These observations show a plateau over the measured interval. The source of the initial handle increase was not confirmed.
