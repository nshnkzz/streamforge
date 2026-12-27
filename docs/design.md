# Design

## Record writes: one `Write` call or two

A record is a 4-byte length header followed by the payload. It can be written in two ways:

- **Single** (`WriteRecordSingleWrite`): copy the header and payload into one buffer, then call `Write` once.
- **Separate** (`WriteRecordSeparateWrite`): call `Write` for the header, then again for the payload.

**Conclusion:** A single write is 1.9x faster for 100 B records because it saves a system call, the two are within 2% at 4 KB, and separate writes are 2.5x faster at 1 MB because allocating, zeroing and copying the payload costs far more than the extra call.

**Profile (1 MB, `-cpuprofile`):** Separate spends 94% of its CPU time in the `write` system call, while single uses 451 µs of CPU per record against 125 µs, adding the `copy` (`runtime.memmove`, 62 µs), the zeroing of each new buffer (`runtime.memclrNoHeapPointers`, 28 µs), about 90 µs of garbage collection, and a `write` call 45 µs slower.

### Results

`benchstat` output from 10 runs of each benchmark. The base is single, so a positive `vs base` means separate is higher: slower in `sec/op`, faster in `B/s`. Rows start with `*` because each row compares the two benchmark functions at one payload size.

```
goos: linux
goarch: amd64
pkg: github.com/nshnkzz/streamforge/scratch
cpu: AMD Ryzen 9 8940HX with Radeon Graphics        
          │ WriteRecordSingle │         WriteRecordSeparate         │
          │      sec/op       │   sec/op     vs base                │
*/100B-32         1.065µ ± 1%   1.985µ ± 1%  +86.43% (p=0.000 n=10)
*/4KB-32          2.694µ ± 5%   2.748µ ± 8%   +2.00% (p=0.008 n=10)
*/1MB-32          321.8µ ± 7%   130.8µ ± 6%  -59.34% (p=0.000 n=10)
geomean           9.736µ        8.936µ        -8.22%

          │ WriteRecordSingle │          WriteRecordSeparate          │
          │        B/s        │     B/s       vs base                 │
*/100B-32        93.15Mi ± 1%   49.99Mi ± 1%   -46.34% (p=0.000 n=10)
*/4KB-32         1.417Gi ± 5%   1.390Gi ± 7%    -1.96% (p=0.009 n=10)
*/1MB-32         3.035Gi ± 6%   7.467Gi ± 6%  +146.03% (p=0.000 n=10)
geomean          749.0Mi        816.2Mi         +8.98%

          │ WriteRecordSingle │         WriteRecordSeparate         │
          │       B/op        │    B/op     vs base                 │
*/100B-32        112.000 ± 0%   4.000 ± 0%   -96.43% (p=0.000 n=10)
*/4KB-32        4864.000 ± 0%   4.000 ± 0%   -99.92% (p=0.000 n=10)
*/1MB-32     1056780.000 ± 0%   4.000 ± 0%  -100.00% (p=0.000 n=10)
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
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1074 ns/op	  96.80 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1051 ns/op	  98.97 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1072 ns/op	  96.99 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1056 ns/op	  98.52 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1075 ns/op	  96.78 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1051 ns/op	  98.98 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1074 ns/op	  96.85 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1049 ns/op	  99.15 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1062 ns/op	  97.91 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/100B-32 	 1000000	      1067 ns/op	  97.45 MB/s	     112 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  394878	      2866 ns/op	1430.64 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  418597	      2723 ns/op	1505.54 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  411861	      2829 ns/op	1449.18 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  424474	      2673 ns/op	1533.89 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  428431	      2692 ns/op	1522.95 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  422293	      2684 ns/op	1527.33 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  415500	      2696 ns/op	1520.88 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  440187	      2617 ns/op	1566.57 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  437971	      2617 ns/op	1566.67 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/4KB-32  	  431258	      2704 ns/op	1516.39 MB/s	    4864 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    3646	    325938 ns/op	3217.11 MB/s	 1056779 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    3681	    318607 ns/op	3291.14 MB/s	 1056779 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    3898	    306397 ns/op	3422.29 MB/s	 1056780 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    3715	    318096 ns/op	3296.42 MB/s	 1056779 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    3158	    343550 ns/op	3052.19 MB/s	 1056781 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    3861	    307726 ns/op	3407.51 MB/s	 1056781 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    3849	    309103 ns/op	3392.33 MB/s	 1056780 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    3495	    342943 ns/op	3057.60 MB/s	 1056782 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    3668	    325015 ns/op	3226.25 MB/s	 1056780 B/op	       1 allocs/op
BenchmarkWriteRecordSingle/1MB-32  	    3612	    328838 ns/op	3188.75 MB/s	 1056781 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  596527	      1998 ns/op	  52.06 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  602695	      1985 ns/op	  52.41 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  608912	      1997 ns/op	  52.09 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  607540	      1978 ns/op	  52.57 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  598680	      1991 ns/op	  52.24 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  602582	      1962 ns/op	  53.02 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  617929	      1964 ns/op	  52.95 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  608666	      1977 ns/op	  52.61 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  605136	      1984 ns/op	  52.42 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/100B-32         	  604605	      1996 ns/op	  52.11 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  387372	      2960 ns/op	1385.04 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  381410	      2970 ns/op	1380.48 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  416008	      2761 ns/op	1484.85 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  419810	      2730 ns/op	1501.82 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  421330	      2735 ns/op	1499.20 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  387674	      2904 ns/op	1411.97 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  422610	      2716 ns/op	1509.82 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  421297	      2727 ns/op	1503.35 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  423480	      2716 ns/op	1509.35 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/4KB-32          	  416200	      2771 ns/op	1479.54 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    7444	    142654 ns/op	7350.50 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    8479	    133316 ns/op	7865.35 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    9050	    127791 ns/op	8205.43 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    9510	    124731 ns/op	8406.71 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    8732	    133278 ns/op	7867.60 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    9264	    128390 ns/op	8167.15 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    9237	    126375 ns/op	8297.36 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    8282	    138417 ns/op	7575.50 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    8460	    134344 ns/op	7805.19 MB/s	       4 B/op	       1 allocs/op
BenchmarkWriteRecordSeparate/1MB-32          	    9435	    124861 ns/op	8398.00 MB/s	       4 B/op	       1 allocs/op
PASS
ok  	github.com/nshnkzz/streamforge/scratch	70.031s
```

</details>

### Environment

| | |
|---|---|
| Go | 1.27.5, linux/amd64, `GOMAXPROCS` 32 |
| CPU | AMD Ryzen 9 8940HX, 16 cores, 32 threads |
| OS | Linux 6.18.58.1-microsoft-standard-WSL2 (WSL2 on Windows) |
| Memory | 7 GiB available to WSL2 |
| Filesystem | ext4 on the WSL2 virtual disk |
| benchstat | golang.org/x/perf v0.0.0-20261209194708-331cfee220ce |

The benchmark doesn't call `fsync`, so it measures writes to the OS page cache, not to the physical disk. Each benchmark goes back to the start of its file after 256 MiB, so long runs can't fill the disk.

### Reproduce

Set `TMPDIR` to a directory on a real disk, because `/tmp` may be held in memory (tmpfs). Go won't create the directory, so make it first:

```sh
go install golang.org/x/perf/cmd/benchstat@latest
mkdir -p ~/.cache/sf-bench
TMPDIR=~/.cache/sf-bench go test -run '^$' -bench WriteRecord -count 10 ./scratch > bench.txt
benchstat -col .name bench.txt
```
