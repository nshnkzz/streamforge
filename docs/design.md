# Design

## Record writes: one `Write` call or two

A record is a 4-byte length header followed by the payload. We compared two ways to write it:

- **Single:** copy the header and payload into one new buffer, then call `Write` once.
- **Separate:** call `Write` for the header, then again for the payload.

**Conclusion:** Single is 1.8x faster at 100 B because it makes one system call instead of two, the two are level at 4 KB, and separate is 2.2x faster at 1 MB because single allocates, zeroes and copies a new 1 MB buffer for every record and so starts a garbage collection every few records.

**Decision:** `WriteRecord` now uses a single write, and the separate version and `WriteRecordWithMode` were removed. The reasons:

- **No header without its payload:** with two calls, a process killed between them leaves a length header in the file with no payload after it. One call closes that gap. It doesn't make a record atomic: a kill during a large write, or a power loss before the data reaches the disk, can still cut a record short. `ReadRecord` reports a record cut short at the end of the file as `io.ErrUnexpectedEOF`.
- **Faster for small records:** single is 1.8x faster at 100 B. At 4 KB the two are level: the 3% difference is well within the ±19% spread of the separate runs.
- **The large-record cost can be reduced later:** most of the extra 1 MB cost comes from allocating a new buffer, which a reusable buffer would remove (see below).

**Not a reason: concurrent writers.** One `write` per record does stop two goroutines' successful writes from mixing inside a record, but that doesn't help this log:

- **Writes are already ordered:** each partition has one writer. It has to assign offsets, track the file position and update the index in the same order as the writes, so it needs a lock or a goroutine that owns the file. With either one, two calls can't interleave.
- **`O_APPEND` doesn't promise a full write:** if the disk accepts only part of a record, Go's `File.Write` loops and makes another system call, so even single can end up with more than one call per record.

The code that produced these results, with both versions and the append-only benchmark, is commit [`cf956c6`](https://github.com/nshnkzz/streamforge/commit/cf956c6504b54fa7e6460b60a5fc5db0b0e48b25) on branch [`bench/single-vs-separate-append`](https://github.com/nshnkzz/streamforge/tree/bench/single-vs-separate-append). `main` keeps only the single version.

### Method

The benchmark appends records to a real file in `b.TempDir()`, opened with `O_APPEND`, because the log only appends. A `bytes.Buffer` would hide the difference, since it makes no system calls. To stop long runs from filling the disk, the file is emptied (`Truncate(0)`) whenever it reaches 256 MiB, with the benchmark timer stopped, so every timed write is still an append.

An earlier version of the benchmark went back to the start of the file instead. At 100 B a run wrote only about 100 MB, so it never wrapped, but at 1 MB it wrote several gigabytes into the same 256 MiB, so over 90% of those writes overwrote existing pages instead of appending. The rows measured different workloads, and those results have been replaced. Appending is slower at every size, because the kernel has to give the file new pages, but the ranking didn't change.

Nothing calls `fsync`, so these numbers measure writes to the OS page cache, not to the physical disk.

### Results

`benchstat` output from 10 runs of each benchmark. The base is single, so a positive `vs base` means separate is higher: slower in `sec/op`, faster in `B/s`. Rows start with `*` because each row compares the two benchmark functions at one payload size.

```
goos: linux
goarch: amd64
pkg: github.com/nshnkzz/streamforge/scratch
cpu: AMD Ryzen 9 8940HX with Radeon Graphics
          │ WriteRecordSingle │         WriteRecordSeparate          │
          │      sec/op       │    sec/op     vs base                │
*/100B-32         1.094µ ± 1%   1.980µ ±  1%  +80.99% (p=0.000 n=10)
*/4KB-32          4.104µ ± 2%   4.230µ ± 19%   +3.07% (p=0.035 n=10)
*/1MB-32          464.6µ ± 9%   210.0µ ±  4%  -54.81% (p=0.000 n=10)
geomean           12.78µ        12.07µ         -5.54%

          │ WriteRecordSingle │          WriteRecordSeparate           │
          │        B/s        │      B/s       vs base                 │
*/100B-32        90.66Mi ± 1%   50.10Mi ±  1%   -44.74% (p=0.000 n=10)
*/4KB-32         952.8Mi ± 2%   924.4Mi ± 16%    -2.98% (p=0.035 n=10)
*/1MB-32         2.103Gi ± 8%   4.651Gi ±  4%  +121.17% (p=0.000 n=10)
geomean          570.8Mi        604.2Mi          +5.84%

          │ WriteRecordSingle │         WriteRecordSeparate         │
          │       B/op        │    B/op     vs base                 │
*/100B-32        112.000 ± 0%   4.000 ± 0%   -96.43% (p=0.000 n=10)
*/4KB-32        4864.000 ± 0%   4.000 ± 0%   -99.92% (p=0.000 n=10)
*/1MB-32     1056777.500 ± 0%   4.000 ± 0%  -100.00% (p=0.000 n=10)
geomean          8.124Ki        4.000        -99.95%

          │ WriteRecordSingle │         WriteRecordSeparate         │
          │     allocs/op     │ allocs/op   vs base                 │
*/100B-32          1.000 ± 0%   1.000 ± 0%       ~ (p=1.000 n=10) ¹
*/4KB-32           1.000 ± 0%   1.000 ± 0%       ~ (p=1.000 n=10) ¹
*/1MB-32           1.000 ± 0%   1.000 ± 0%       ~ (p=1.000 n=10) ¹
geomean            1.000        1.000       +0.00%
¹ all samples are equal
```

<details>
<summary>Raw <code>go test</code> output</summary>

```
goos: linux
goarch: amd64
pkg: github.com/nshnkzz/streamforge/scratch
cpu: AMD Ryzen 9 8940HX with Radeon Graphics
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1110 ns/op	  93.73 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1102 ns/op	  94.38 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1074 ns/op	  96.81 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1094 ns/op	  95.10 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1094 ns/op	  95.03 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1098 ns/op	  94.69 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1094 ns/op	  95.03 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1094 ns/op	  95.11 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1093 ns/op	  95.15 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1093 ns/op	  95.17 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  254301	      4833 ns/op	 848.34 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  289682	      4074 ns/op	1006.50 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  292611	      4160 ns/op	 985.56 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  279028	      4049 ns/op	1012.57 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  286086	      4024 ns/op	1018.98 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  299740	      4134 ns/op	 991.72 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  291123	      4044 ns/op	1013.78 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  281187	      4144 ns/op	 989.42 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  287173	      4170 ns/op	 983.19 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  298672	      3999 ns/op	1025.24 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    2643	    479059 ns/op	2188.83 MB/s	 1056779 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    2454	    489063 ns/op	2144.06 MB/s	 1056776 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    2516	    442033 ns/op	2372.18 MB/s	 1056776 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    2539	    475683 ns/op	2204.37 MB/s	 1056776 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    2403	    439094 ns/op	2388.06 MB/s	 1056779 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    2349	    440159 ns/op	2382.28 MB/s	 1056775 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    2350	    453608 ns/op	2311.65 MB/s	 1056778 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    2990	    438724 ns/op	2390.07 MB/s	 1056779 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    2181	    552108 ns/op	1899.23 MB/s	 1056777 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    2010	    507442 ns/op	2066.40 MB/s	 1056779 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  587798	      2001 ns/op	  51.96 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  604279	      1982 ns/op	  52.47 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  608088	      1993 ns/op	  52.19 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  610028	      1978 ns/op	  52.58 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  608658	      1976 ns/op	  52.63 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  608331	      1960 ns/op	  53.06 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  596784	      1982 ns/op	  52.48 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  602377	      1993 ns/op	  52.18 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  607879	      1974 ns/op	  52.70 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  596905	      1972 ns/op	  52.74 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  284910	      4900 ns/op	 836.76 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  265192	      5141 ns/op	 797.53 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  243310	      5033 ns/op	 814.56 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  252163	      4607 ns/op	 889.88 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  282992	      4125 ns/op	 994.06 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  290649	      4092 ns/op	1001.99 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  289140	      4233 ns/op	 968.60 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  276127	      4150 ns/op	 988.06 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  284629	      4071 ns/op	1007.05 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  287493	      4227 ns/op	 969.99 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    5524	    218206 ns/op	4805.47 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    5934	    215086 ns/op	4875.16 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    5932	    200379 ns/op	5232.97 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    5902	    203957 ns/op	5141.18 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    6002	    209239 ns/op	5011.41 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    5870	    211620 ns/op	4955.00 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    6142	    201675 ns/op	5199.37 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    5920	    212820 ns/op	4927.06 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    6103	    210692 ns/op	4976.84 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    5888	    207771 ns/op	5046.80 MB/s	       4 B/op	       1 allocs/op
PASS
ok  	github.com/nshnkzz/streamforge/scratch	78.560s
```

</details>

### Where the time goes at 1 MB

CPU profiles from one 5-second run of each version at 1 MB (`-benchtime 5s -cpuprofile`). In that run single took 385 µs per record and separate 207 µs. Every profile sample is sorted into exactly one row below, so the rows add up to the totals. Samples taken while the file was being emptied are left out, because the profiler keeps sampling while the benchmark timer is stopped.

| µs of CPU per record | Single | Separate | Difference |
|---|---:|---:|---:|
| **Benchmark goroutine** | | | |
| `write` system call | 240.4 | 203.2 | +37.2 |
| `copy` into the new buffer (`runtime.memmove`) | 50.3 | – | +50.3 |
| Zeroing the new buffer (`runtime.memclrNoHeapPointers`) | 23.8 | – | +23.8 |
| Starting a GC: the allocation crosses the GC threshold and wakes other threads (`gcStart` → `futex`) | 56.7 | – | +56.7 |
| Other | 1.3 | 2.1 | −0.8 |
| *Subtotal* | *372.6* | *205.3* | *+167.3* |
| **Other threads** | | | |
| GC mark workers (`gcBgMarkWorker`) | 82.5 | – | +82.5 |
| GC sweeping | 7.1 | – | +7.1 |
| Scheduler: threads woken for the GC looking for work (`findRunnable`, `futex`) | 52.2 | 2.1 | +50.1 |
| Other | 1.9 | 0.4 | +1.5 |
| *Subtotal* | *143.7* | *2.5* | *+141.2* |
| **Total CPU** | **516.3** | **207.8** | **+308.5** |

**CPU time is higher than elapsed time.** Single uses 516 µs of CPU per record but takes only 385 µs, because the profile adds up CPU time on all threads. The GC mark workers and the threads woken to help run on other cores at the same time as the benchmark goroutine. The goroutine's own 373 µs is what matches the elapsed time. Separate barely triggers the GC, so its CPU and elapsed times are almost equal.

The `write` call is 37 µs slower in single. A likely reason is that single passes a newly allocated buffer each time, which isn't in the CPU cache yet, while separate keeps passing the same `payload`. The profiler can't see inside the kernel, so this hasn't been confirmed.

### Reusing the buffer (not measured)

`WriteRecord` could keep one buffer and reuse it instead of allocating a new one for every record. These are predictions, not measurements.

- **What disappears:** the zeroing, which happens only when the buffer is first created; all the GC work, because no garbage is created (the GC start, the mark workers, sweeping and the woken threads); and probably the 37 µs of slower `write`, if the cache explanation is right, because the same buffer stays in the CPU cache.
- **What stays:** the `copy` into the buffer and the kernel's copy into the page cache.
- **At 100 B:** little change, about 1.05 µs against 1.09 µs today. A 112-byte allocation is cheap and starts a GC only every few tens of thousands of records. Single would stay about 1.8x faster than separate.
- **At 1 MB:** removing the GC start (57 µs) and zeroing (24 µs) leaves about 300 µs per record, or about 265 µs if the slower `write` disappears too. Separate takes 207 µs in the same run, so it would still be faster by roughly 1.3–1.45x, because the 50 µs `copy` remains.
- **With two goroutines:** a single shared buffer breaks. While goroutine A is still writing its record, goroutine B can overwrite the buffer, so A writes B's bytes or a mix of both, such as one record's header with another's payload. A reader then misreads where every following record begins. The race detector reports this as a data race. In the log this doesn't arise, because the partition's single writer already holds a lock or owns the file, so the buffer can belong to that writer. Code that calls `WriteRecord` from several goroutines without such a lock would need a buffer per call instead, for example from a `sync.Pool`.

### Environment

| | |
|---|---|
| Go | 1.27.5, linux/amd64, `GOMAXPROCS` 32 |
| CPU | AMD Ryzen 9 8940HX, 16 cores, 32 threads |
| OS | Linux 6.18.58.1-microsoft-standard-WSL2 (WSL2 on Windows) |
| Memory | 7 GiB available to WSL2 |
| Filesystem | ext4 on the WSL2 virtual disk |
| benchstat | golang.org/x/perf v0.0.0-20261209194708-331cfee220ce |

### Reproduce

Set `TMPDIR` to a directory on a real disk, because `/tmp` may be held in memory (tmpfs). Go won't create the directory, so make it first. On `main` this measures `WriteRecord` alone. To rerun the comparison, check out `bench/single-vs-separate-append` and use `benchstat -col .name bench.txt` instead.

```sh
go install golang.org/x/perf/cmd/benchstat@latest
mkdir -p ~/.cache/sf-bench
TMPDIR=~/.cache/sf-bench go test -run '^$' -bench WriteRecord -count 10 ./scratch > bench.txt
benchstat bench.txt
```

To profile one size:

```sh
TMPDIR=~/.cache/sf-bench go test -run '^$' -bench 'WriteRecord/1MB' -benchtime 5s -cpuprofile cpu.prof ./scratch
go tool pprof -top scratch.test cpu.prof
```
