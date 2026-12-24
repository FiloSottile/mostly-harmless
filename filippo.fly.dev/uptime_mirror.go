package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"filippo.io/torchwood"
	"golang.org/x/mod/sumdb/note"
	"golang.org/x/mod/sumdb/tlog"
)

// The mirror test log is a static issuance log for an MTC CA (c2sp.org/mtc-tlog)
// consisting of three null_entry records and a single checkpoint. The CA
// cosigner's private key was discarded after signing that checkpoint, so the
// log never grows.
const (
	mirrorTestOrigin = "oid/1.3.6.1.4.1.66252.129.1.0.1"
	mirrorTestVKey   = "oid/1.3.6.1.4.1.66252.129.1+20b60f0e+Bnz8Wez6lYi+FOvvQwECNzMsnC2SxqDU1R1XBQq3OXKhwhQkke7XAtcRF/m9Gi82YjsSm+7oQc5pfCLPWmKYK42H1YKnYXpP4Nk2JH1VfpOGCx0cHCCOd9IaNgSrlB+GP9m0tbKWSwG0loN/vIsGH1kQiV73LV5kAoIMyHmuPCBn8DHJYPIngUy0sQdNwMBL5RyOyD+KhR7ALRrLtGimjeWVBDGgP51kDfiqactBs0IFGuIcBcGbDgtrLvRlsnipHqhCmTR984u7hh8MJd5zJm0bkku1waGKE4igvK4v3zyCU+UPMbU+aYSJgSCMNBk6uQQVAUPydmWmmy+sXoRjiFtwhkS51mJuAuloUHTCwN0CcP/Nb7ac53uPq4IypcDHjI+TUp7NOQ6ptFxTApCFbhJTWI39746xljiq7mBeWO7i1kM7yWtYg8uCekLpi7PlKUM4DcMxYJGk1SwyYJS73XHJe0z/v6yU4NpKkFr1zMrmf1e9auBUnLruQC/uXuiEmHiqW5RPDNk0rZG0S+R9YUn1GSjZqovmVXVOwujsfTlgylvHKkF4yycZXxbl+OsWaDMzS8wWwFdEdh+EhcLgGodP0KiwyRimjp61EPnTp97LqZ7RBaFTsPNk+d/0/uIfjhkDQYta7WNIvpwJOqXDPhTjcK+UkzSIuBb5puPxNGhABX+kd+xJuBIBf55yJDbNSYyOkrJypxzzAWHmEqwF7XEIY92qhozmeOXZRcyNpqHIVHBFBtWB1zWYtrxn++MPqFi0H2GjnEwclEPQZdbfYIh6mBBlQrq59XcRiVsSoS0lzijb8S7Yj8ZG/OS7QoFpqAbrTyOigPg/koTCwVhUDJDq16e1ZH3ViB6CHMlraOLwohbs2IDKxz+4v3tJrcLRcT3Od6hyAhAYfAq6XV1C5bqdTGFzJOgbO9JAbVfU2LRXnQr7tVaV23ZetskmJzr2YHzU0YTzlhBDQJthLd1X6PF92bspIZLeBhvAQL0KOI0DsDMjdDovF8YctADOA+baWAVRLp4N2Xke8TLvVIWYjwbylD2R3HlRgQDZl0NuEqxnF9JkZZNMdYz+QGfBWuN/Uw4leHbwDjbGBVQ7jaJ5WcbMw+EBPGvwNlaKDt8lHNzQ5Jwl2ZWd4Kb0otJ0SyqUZbmnt2d92MHBDAFn3AguONmjh/0eCphwD4ko2Vj8CTfMXlKbQmY3K65xdUMCuTV/TAEN86nQkVRxK97gUA5wRnliIqthTdpbGdTqb1lVwiZ02/CbDvwFFuEL0rmOlaevpPUyqFmsf42wuZLMtpYVhtAjVnfvMKsFTk3pHaR6DanvpcrbB6i5M56eJDFwaqiOFRojJtdNWuEtdkELALa/xGr/cdUz3jzP2h7fn3NMYSJCh0ShkkFjUfO1r96y/IC3eXaimL+NHehrt8ZjeI5X+4Yp6Grw62ElVYj+v8dU1PIVVSgQyAnJINjZvsnVkHxY2Rmyq28xCBtB0sYW06o70MaohMgp7Xgc61CfrSa6PsfSstfnFgc8HLgRJL2ws/xrbUScL1EidH7mz7J4C7QkEo5FpFADM/MvWkjFsXJNDP2KXPKYJRvzCDPnzY4hwYY72se36oYx6SfQ2KC3QXG8xr+HHrZiXxYm5yzEv3ZxFml56IHaiOOXvvvgPhOuPV+NfbxTF7JQ9zD8G6FW5ktWP83gvZ0X2Fk+lVZipIgI7PqZvOErwkOH0KZ6fr/L+I6d7Aa8mBoeLpxdNiwde4AGIBY="
	mirrorTestSize   = 3

	mirrorTestCheckpoint = `oid/1.3.6.1.4.1.66252.129.1.0.1
3
8yDQAFHLnsABeNlvq2/R+EUx+NHgJMq/3X8yyi41H0s=
`
	mirrorTestSignature = "— oid/1.3.6.1.4.1.66252.129.1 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\n"

	// Subtree [0, mirrorTestSubtreeEnd) is a proper aligned subtree of the
	// size-3 tree, so its hash differs from the checkpoint root and requires a
	// non-empty inclusion proof.
	mirrorTestSubtreeEnd = 2

	// mirrorTestKey is the SubjectPublicKeyInfo PEM encoding of mirrorTestVKey,
	// matching the cosigners.pem format used by the Chrome Quantum-resistant
	// Root Program.
	mirrorTestKey = `-----BEGIN PUBLIC KEY-----
MIIFMjALBglghkgBZQMEAxEDggUhAHz8Wez6lYi+FOvvQwECNzMsnC2SxqDU1R1X
BQq3OXKhwhQkke7XAtcRF/m9Gi82YjsSm+7oQc5pfCLPWmKYK42H1YKnYXpP4Nk2
JH1VfpOGCx0cHCCOd9IaNgSrlB+GP9m0tbKWSwG0loN/vIsGH1kQiV73LV5kAoIM
yHmuPCBn8DHJYPIngUy0sQdNwMBL5RyOyD+KhR7ALRrLtGimjeWVBDGgP51kDfiq
actBs0IFGuIcBcGbDgtrLvRlsnipHqhCmTR984u7hh8MJd5zJm0bkku1waGKE4ig
vK4v3zyCU+UPMbU+aYSJgSCMNBk6uQQVAUPydmWmmy+sXoRjiFtwhkS51mJuAulo
UHTCwN0CcP/Nb7ac53uPq4IypcDHjI+TUp7NOQ6ptFxTApCFbhJTWI39746xljiq
7mBeWO7i1kM7yWtYg8uCekLpi7PlKUM4DcMxYJGk1SwyYJS73XHJe0z/v6yU4NpK
kFr1zMrmf1e9auBUnLruQC/uXuiEmHiqW5RPDNk0rZG0S+R9YUn1GSjZqovmVXVO
wujsfTlgylvHKkF4yycZXxbl+OsWaDMzS8wWwFdEdh+EhcLgGodP0KiwyRimjp61
EPnTp97LqZ7RBaFTsPNk+d/0/uIfjhkDQYta7WNIvpwJOqXDPhTjcK+UkzSIuBb5
puPxNGhABX+kd+xJuBIBf55yJDbNSYyOkrJypxzzAWHmEqwF7XEIY92qhozmeOXZ
RcyNpqHIVHBFBtWB1zWYtrxn++MPqFi0H2GjnEwclEPQZdbfYIh6mBBlQrq59XcR
iVsSoS0lzijb8S7Yj8ZG/OS7QoFpqAbrTyOigPg/koTCwVhUDJDq16e1ZH3ViB6C
HMlraOLwohbs2IDKxz+4v3tJrcLRcT3Od6hyAhAYfAq6XV1C5bqdTGFzJOgbO9JA
bVfU2LRXnQr7tVaV23ZetskmJzr2YHzU0YTzlhBDQJthLd1X6PF92bspIZLeBhvA
QL0KOI0DsDMjdDovF8YctADOA+baWAVRLp4N2Xke8TLvVIWYjwbylD2R3HlRgQDZ
l0NuEqxnF9JkZZNMdYz+QGfBWuN/Uw4leHbwDjbGBVQ7jaJ5WcbMw+EBPGvwNlaK
Dt8lHNzQ5Jwl2ZWd4Kb0otJ0SyqUZbmnt2d92MHBDAFn3AguONmjh/0eCphwD4ko
2Vj8CTfMXlKbQmY3K65xdUMCuTV/TAEN86nQkVRxK97gUA5wRnliIqthTdpbGdTq
b1lVwiZ02/CbDvwFFuEL0rmOlaevpPUyqFmsf42wuZLMtpYVhtAjVnfvMKsFTk3p
HaR6DanvpcrbB6i5M56eJDFwaqiOFRojJtdNWuEtdkELALa/xGr/cdUz3jzP2h7f
n3NMYSJCh0ShkkFjUfO1r96y/IC3eXaimL+NHehrt8ZjeI5X+4Yp6Grw62ElVYj+
v8dU1PIVVSgQyAnJINjZvsnVkHxY2Rmyq28xCBtB0sYW06o70MaohMgp7Xgc61Cf
rSa6PsfSstfnFgc8HLgRJL2ws/xrbUScL1EidH7mz7J4C7QkEo5FpFADM/MvWkjF
sXJNDP2KXPKYJRvzCDPnzY4hwYY72se36oYx6SfQ2KC3QXG8xr+HHrZiXxYm5yzE
v3ZxFml56IHaiOOXvvvgPhOuPV+NfbxTF7JQ9zD8G6FW5ktWP83gvZ0X2Fk+lVZi
pIgI7PqZvOErwkOH0KZ6fr/L+I6d7Aa8mBoeLpxdNiwde4AGIBY=
-----END PUBLIC KEY-----
`
)

// mirrorTestEntries are three MTCLogEntry records of type null_entry (0x0000)
// with empty extensions (0x0000).
var mirrorTestEntries = [][]byte{
	{0, 0, 0, 0},
	{0, 0, 0, 0},
	{0, 0, 0, 0},
}

// mirrorTestTree holds the precomputed Merkle tree hashes for mirrorTestEntries,
// used to derive subtree hashes and inclusion proofs on the fly.
var mirrorTestTree = func() tlog.HashReader {
	tree := torchwood.NewHashReaderOverlay(0, nil)
	for _, e := range mirrorTestEntries {
		if err := tree.AppendRecordHash(tlog.RecordHash(e)); err != nil {
			panic(err)
		}
	}
	return tree
}()

// knownMirrors lists the mirrors eligible for uptime checks. Unlike witnesses,
// MTC mirror vkey names are OIDs rather than hostnames, so each mirror needs an
// explicit submission prefix. Mirrors are addressed in check URLs by "name+hash"
// (e.g. oid/1.3.6.1.4.1.99999.1+d2982f98) to keep URLs short despite large
// post-quantum keys.
var knownMirrors = []struct {
	prefix string
	vkey   string
}{
	{"https://mirror.mtc.magnolia-ca.eu", "oid/1.3.6.1.4.1.66252.100+7c8a7b2a+BiWPOwWxsmAr7pYAgqgn1OnYId2WR5lErbfDre+srSRnLXJc+guJCsvH+xTEnOFxnHTmGoGgP1t+SGeZnwbqd/Nc/lPeB+Y1G+OKiJdbaGrVeWCi0jH5J1hMfl4nROrcp1cmvG7bDN/0rlSIihXc2vcUS/sAejDM5xcTOss4FTi62M9YiboO+RpXv6irmtW1HhjtVFCaFqfmY7/2tgPvxlBhqKXTMvrOHpmkv39IsZKylgjRnncxC5AYl+KIFDaEpyrx45tWVhO1qsyvMpgNpCyBIuvHfpG7cOsEum0UVv6LMWal+vfSw4MKWYI+QXS0CY9vbXsxHFNisblrm87cj0QMNPacXuVO3CSEtzU6WDauSuxNrXNXwMsVB/K+n2q78ZTBtx1uu7HgxushPEi6uDRc9San4/z8gy1wF4qlDK9KLt754ai/v5skCiM8ZJYfB9beYcOmxtamKyLD8JXPC3716ks6Ao2YQnpdtiwcKn08Kr4N1G5J9GtLPyWsHHwy/q8GeqhwZGv5P1FQFBKP+n5QplDJ30uk/WRYn46v9q8LJbmMDBYkzAdSJxplwIn6Dn4Qb/TZdTwiwWZuqL4IJ9704cJHbABWI+Rs8QPfoTR7SheVwFwRQSZJfWCVpLcyJk4dS4Z3dgXRA2tDac4dqSugc8ZFoU0qjQsbj98f8O/tmg4GZn2aYJWpbrebTlnd8RazqkptQx7kyb/TDAZK1Df29OqV+yZuINOO26P9PTgTMe8hlsX5Ho1zegL3aKqPxbz9UQ6TtnYUz1t5YEHxqQ105Xp0ayQw5HbRf55h89TCdRBJSGc3ezbq9Gx4reON8v7iJSOEarf8JrU/A9aG+BTl7udsVEsneHQUFD1xIzEWhNlzDvIz8tZ/QIpw1LTQVZ9G7LKkK3is/oKXc/u72ypBxevlYEsiAFb6sWK4xHOWSo4Z/ZL5qnyd+5uTLnzkpjNibWkZbwTb1aBUa/N+Y2gwnMesRa6bxLc3hFYp/bPIrt0Yl0M/awSomKhwqQcxPlNdUiXrAxITLAdHxYtLfbu9c7fmL3yb+e6obve+CEaVhUuuMwoVntx6oeIxIUXD67OTU4IXIw/+JJWBiU+r0p0Q67vw12h1MJWo19wio0S5o7BFqMzhJ7ejcAC9JNHipJExZtVHeNEQRs10B+gX3GS7yiDg6RdnrhRy+jaFqHGWwppg+kqorXrKKqy10YTyziTwkY/BBqUPgggzvG6a0z/udYzuRHqVbZ114pcGyFZDMaNwNIcl9K0Sm6OTMu+fcvkktdU0NDMyWUu1DFLRzQjUhF1BcaTe7sTcluGAdw0xu7FWvDcx4IHV1Dt9dxrk+9jZagM9bL9oHPm3RKd+ASU0a+v8ZQtXlIAPLJGCOy1+ArOZNE8/O/FdFG5DLZS+JKC6l9zA2djVK1+QphwnPbdYfb1GeSJ5WozjaS6SRbRxwPAMR0YnC1TqPOKRy2mYMrTzzH59MH+73G1Cv1rvacRmZJ9SGHiOI/93k2BrNqWZb7oVif/8M0PZ0/SY5MO8wXxxFV6WzQ9GC1ZETlH43Y/W4/ljIBlcY6VoKoo4BHF4Dv38EHX4/ibTcgsXc8LX9+wJQ114nBoLSDy4aN5FJpIycI9fqK1xYiJ5h5OA4ydzWzbldaNRKjGXsahD3kOHMporEtqtq+8OuU/0iYij3soy8KzKRZWo3/hDVoz0DOtaWNuZucV72mkGLYY91T6ZvhrFwfpEywkZbKR5sSDukys="},
	{"https://witness.navigli.sunlight.geomys.org", "oid/1.3.6.1.4.1.66252.128.0+48393f19+Bq0wMP7Rj3SOgT76KZN3h+Mp1bW2bGOb4sMEiSD/2a1PZ4UHRX49PfGvUK0CZppyjL1Km523qDQYmTqblEoipGLRsr5SXRKDeB8MFMym1DCAc2AoYdpE2ua0G2P9sv7gNLFGEnBI3dcalY6ZrhGnYC1bqnC5QCVqgVqQX3wNf+eui48q4nXCKa6Pn8/pPEzSGx2GtiOztXdHr6B2J5A8nq+Kb4MHujIK5QOx1+7615oqKdcf79U6zJi8rJMF3ABXV4AAucBogdCiz9vq+otPsplLbNoPRhALFXDF1RqTPbgitVxXu8rjJ2d75u/QH7bJjhDLRyVe4umpebC1CseFjFhds1354ukTUPohcQZObvdbpicDS4oRZ7SN48yeAG9hm8Ar7OvTe1jPmuB4P0X7K7pUhXO5tt+BxxzrAoovWRs85Z54uaBHHy4b75MHk6yvQJOe+T+mRpUJ7x8x+2AjBEbl3UOrM2c8ovwDfEq/O6Cr9vrWkjNbjXePnyT8heqovoHg1jyFjJCoUQ0xoHAEzOSB95ZLoi5HE2VYUeCe3YgR1TgGdlScSL9z1Mqer9R7JD2hk8jAY4f/VFU6fjv/n8E1wPu65qT87Fg4xJibF3E0WzsWUmpevNszWy4TKXXOwZOJBmxsuMP5zTCmfgpXiEskCXy0h4pM3YycCREwaOEZbKYdedpiP6QalQvPDuejk79yIaMg2nz2isshk4hnenkBCtvka2akyCuAAVdck3O2/pm9uFdFBP/13N4b6Yp9pShKfD8ZOQGtqBeR7e2EEDSu71ozVMrTluaGIqpnsFJszSPMgQeKLLscNSkYiiF+ZEy2yGluzhf8/q2xBdUcC3OeiznaTTJzRJl/LA+Vd1kcA5fi1rEKDRny1RJsYivSLnsyP5YWD810ZRxZ5zJaDCMv2DQlTUECnmRCucqsQp3j1hSrzahdPbCRzv3SbN1h9gb/JDZgeNwAhbXytbEkVS/GNH9KMQtIz21cY73z0RNdxIQPBUmSCflo798pBz6gXdVgT6esjjClwmsRLX5njHUSshJcoZ0l1ZchegAzERw6J3dtO5hTG2sg6G+PDvk7FfF28bg5KPBChqNGy6uSA0sWIA7GGho/3dPxCxQw6nl6Wfs1SVGkOYKwjcJyLahoObhRkFOgJo02MyNuHdIE3h5YlPw2CBX0L7vCQovUPP5zK0G7DnXf72r99rIhwR46TjvZNRVHQ+HN3kGu/lUlCBdR1q6y4yWBuJGQ+9YAgp0uypvzMcgx2Kvs3DyBoJosoyMjTEICu5irZQWz6f2RiGW8k5GQTLTuycr21aXnJekHG+78UIo39wD1numMamGj/QyU2AOVvydOrQgYOORVyyEqGtKZH+Nllz4TUMN/GnQihijw/9h6cZrB7w0jZ/Aa1BhsjqtSxct035NjPXudPE8ed3VQfd9EXhZx2eQ/k6esocHIvSLNE8hlmD91VcCPvISbDraNYx3rfBVSQu7edL/A6GMTz9a/GMFL383Eg0cmYkqUIPet0maFcjyrIlceMdTwLuIyS+1+n/jnw/HSskMZxnoAthkACP37CFRK6W9KTaUXG+nOwQ/JqhjJHmzpOYo5Oa5F1hZq3SlMKEBZBLlzHV8HIVUZRqJ2OzB5LAmiMKl9UTiItwifkYup7daS5k+GhJICztE812XBJce2ER+6xEE3J3Tx6Rrh4mKLcGWkkzyb5wlHphogskQdpmPlHiBJ2RFns7LB8r7xApH3Paw="},
	{"https://mirror.exp.magnolia-ca.dev", "oid/1.3.6.1.4.1.66252.99999.3+d2982f98+BpJxBjjuMZ2BL6Sg9mi+7BDtBCIfBo7jiKrpUHRrWSLPCuZ5ARJto4e+CZTRuuFSC9+n4rTsY4R/LsY+SFZ2CwKG3tjgmQxuWr7fe33OeR+hEwbjAwVm+QEsG0i5Uxb8L3VRYU3Ef/juLpoX2FIpBiaXIA2bXUskAvGOLBlr6eEQ/W4t/8cZtVSJIxBpVfa8U+pkRysNhPoM4sh/KemYTJkwO+99VTpoa+3a/6CCbq4ERu62HGdn3/76bXly2DM85lQawNLlGwHWf/b2O/qCTV1KErWEcb5mEkcPK7IRCl2X3YFqfvnbduMnLR/vJoB7Q1T577c9TDDQvHPlQKk/xXMr8U+cdfrhK87KzRVtCvaTGpiwxG2Lo15lkHUFk3fnO14zyu07+2aGhsQtyRW1fC5czMsZjZSXWyzq/jPLopniKJgYAORT4UFBhQrwDWzmKXrGsX7lQAE4Y23N9tngWWYVhgTsgcIDcr5y7fVbibCmFRZ/8uD7p+SeQe3TXXJPhvzfC1JWtJa9pO9rVyUtBhNCHFs5H80U2Q2BYI6gBchCyNJG31KjHda2kvIcYQcs2l+go+g6rfd0ZZbbSYnDo4/SD7MwcY0X8ieV13n255YI9jM33aOCB0DUZjJlm/pXT3L/zhyfsaGvmVW3Loof00+RCIj8Bkg/hNg1thGok6dY/fORGoVH7qUOfDUQ6dQD4IdiEXEeI0i4CP2Ld4Juz8NPyIiPITuTFjePvAns+F/IleFiAuLjT4YiyLmV9zVsVhsl0u1nJQyUXd5sOasomgE0eE6xe/4wex2HEBrXWkVLWtH3jFpH48layYpigbYZIqwsONB11+Lij/CkRbDKVEgaUsKnCAszCbq/5I/T9X2JwoGsUzMeBjbG7fHcsNos+8rbUYRTCqjdwWOVhwZLMprTrebqNTl4tYr1479fmyzoWcQYDWSV5/xh8iom85qkbdX6DXLdx4xpY8dshpNGhMzrviBl0LYgDE6FqCf3QUeMsrAjxgIg8CwC5hIpsb3gUpNqjNuBsJuIbFX16Gdnh/AMCa3UITFMzHPi/R0DvFKPGmrSMzkJGAOpKi/6dMUFPJvo+WR15OrcIHRuT6B81ifFk0wg3XKSp5EWXo4u8PhcCAuQajBd52aBSdOIFhmc7bkX5HGcIQFNiq+e/jSOC2N+Hkf2ng8Gw81D9uTIrn1W2zu+D9OzeOh+STg+res1wxwYaJ25ypA7bi6+uapW21l+zyM63/pJ6Z2jJkcnIRMaptgVBJNqeysicC57iD3tYrZXYTUyExHE684cC6A47vPNRZqngZ7wwEU9e2IhPDsk8nKRaq8LTy67Lx9M/84iHX9NVVQ5Xq6vm//+HnjB+Kasp9+DObQ2H5N0S2C96z5XUFKC/ryhiM5wQ7n6PmO3kuvforqHSQHluqc61f9IWEE4mQzKO244e5H5jbLfnkpQEAVVC6asLN6OQV324e0FuL21uBYM7EkFBqSo9JBIQiRanIX7puZw5idnJGvf1DHDJ2qIKlva0OWPn4jojSy6LIm7b1VZ17Se9MAvndF8eNrbm2IOqFBMedrK4oLrkOri2PUf/y65X7ivnZslTex0AuKBk8WkpxjXhNTsh0y7rTkxmeP2KzNC8r9OeW8FY9SDspnjVPJcon0KXCkLtwZC8qvhIboUAPGMwONs/SF+F93CerUeHJjVuGZK39I4RiappG8f0jl528JDMfeNUqwamCbEn+Hedg7NVipAuJXO2Xk="},
}

type mirror struct {
	prefix   string
	verifier *torchwood.CosignatureVerifier
}

// mirrors indexes knownMirrors by "name+hash" for check URL lookups.
var mirrors = func() map[string]mirror {
	m := make(map[string]mirror)
	for _, k := range knownMirrors {
		v, err := torchwood.NewCosignatureVerifier(k.vkey)
		if err != nil {
			panic(fmt.Sprintf("invalid known mirror vkey %q: %v", k.vkey, err))
		}
		m[fmt.Sprintf("%s+%08x", v.Name(), v.KeyHash())] = mirror{k.prefix, v}
	}
	return m
}()

// uptimeMirror registers the uptime.geomys.org/mirror/ endpoints, which serve
// the static test log and exercise c2sp.org/tlog-mirror instances against it.
func uptimeMirror(mux *http.ServeMux) {
	var known []string
	for _, k := range knownMirrors {
		known = append(known, k.prefix+" "+k.vkey)
	}
	mux.Handle("uptime.geomys.org/mirror/{$}", listHandler("uptime_mirror.html", "<!-- known-mirrors -->", known))

	// Configuration endpoints so mirrors can enroll the test log via either a
	// logs/v0 log list or a cosigners.json + cosigners.pem pair.
	mux.HandleFunc("uptime.geomys.org/mirror/log-list", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintln(w, "logs/v0")
		fmt.Fprintln(w, "vkey "+mirrorTestVKey)
		fmt.Fprintln(w, "origin "+mirrorTestOrigin)
		fmt.Fprintln(w, "qpd 86400")
		fmt.Fprintln(w, "contact https://uptime.geomys.org/mirror/")
	})
	mux.HandleFunc("uptime.geomys.org/mirror/cosigners.pem", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-pem-file")
		io.WriteString(w, mirrorTestKey)
	})

	// Expose the static test log as a tiled log (c2sp.org/tlog-tiles) under CA
	// base URL https://uptime.geomys.org/mirror/ca, log number 1.
	mux.HandleFunc("uptime.geomys.org/mirror/ca/1/checkpoint", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, mirrorTestCheckpoint+"\n"+mirrorTestSignature)
	})
	mux.HandleFunc("uptime.geomys.org/mirror/ca/1/tile/0/000.p/3", func(w http.ResponseWriter, r *http.Request) {
		for _, e := range mirrorTestEntries {
			h := tlog.RecordHash(e)
			w.Write(h[:])
		}
	})
	mux.HandleFunc("uptime.geomys.org/mirror/ca/1/tile/entries/000.p/3", func(w http.ResponseWriter, r *http.Request) {
		for _, e := range mirrorTestEntries {
			w.Write(binary.BigEndian.AppendUint16(nil, uint16(len(e))))
			w.Write(e)
		}
	})

	mux.HandleFunc("uptime.geomys.org/mirror/check/{vkey...}", func(w http.ResponseWriter, r *http.Request) {
		m, ok := mirrors[r.PathValue("vkey")]
		if !ok {
			http.Error(w, "unknown mirror: expected the name+hash of a known mirror", http.StatusNotFound)
			return
		}

		// Fast path: an empty add-entries upload (start == size) asks the
		// mirror to re-cosign the existing checkpoint. If the mirror hasn't
		// seen this log yet or lost its state, fall back to submitting the
		// checkpoint and uploading all entries from scratch.
		sigs, err := mirrorAddEntries(m.prefix, mirrorTestSize)
		if err != nil {
			if err := mirrorAddCheckpoint(m.prefix); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			sigs, err = mirrorAddEntries(m.prefix, 0)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		}

		// Verify the checkpoint cosignature and make sure it was freshly
		// minted rather than replayed.
		signed := []byte(mirrorTestCheckpoint + "\n" + string(sigs))
		n, err := note.Open(signed, note.VerifierList(m.verifier))
		if err != nil {
			msg := fmt.Sprintf("invalid mirror cosignature: %v", err)
			http.Error(w, msg, http.StatusBadGateway)
			return
		}
		cosig := n.Sigs[0]
		t, err := torchwood.CosignatureTimestamp(cosig)
		if err != nil {
			msg := fmt.Sprintf("error parsing mirror cosignature: %v", err)
			http.Error(w, msg, http.StatusBadGateway)
			return
		}
		if time.Since(time.Unix(t, 0)) > 1*time.Minute {
			msg := fmt.Sprintf("stale mirror cosignature: timestamp %d", t)
			http.Error(w, msg, http.StatusBadGateway)
			return
		}

		// Exercise /sign-subtree using the fresh checkpoint cosignature.
		subtreeHash, subtreeSig, err := mirrorSignSubtree(m.prefix, cosig)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		if !m.verifier.VerifySubtreeRaw(mirrorTestOrigin, 0, mirrorTestSubtreeEnd, subtreeHash, subtreeSig) {
			http.Error(w, "invalid mirror subtree signature", http.StatusBadGateway)
			return
		}
		fmt.Fprintf(w, "mirror signatures valid, timestamp %d\n", t)
	})
}

// mirrorAddCheckpoint submits the test log's checkpoint to the mirror's
// /add-checkpoint endpoint.
func mirrorAddCheckpoint(prefix string) error {
	body := func(old int64) io.Reader {
		return strings.NewReader(fmt.Sprintf("old %d\n\n%s\n%s",
			old, mirrorTestCheckpoint, mirrorTestSignature))
	}
	// Optimistically assume the mirror already knows the checkpoint at its
	// full size; a 409 Conflict means it expects a different size (0 for a
	// brand-new log), so retry from zero. Both cases have an empty consistency
	// proof.
	resp, err := uptimeClient.Post(prefix+"/add-checkpoint", "text/plain", body(mirrorTestSize))
	if err != nil {
		return fmt.Errorf("error submitting checkpoint: %v", err)
	}
	if resp.StatusCode == http.StatusConflict {
		resp.Body.Close()
		resp, err = uptimeClient.Post(prefix+"/add-checkpoint", "text/plain", body(0))
		if err != nil {
			return fmt.Errorf("error submitting checkpoint: %v", err)
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("error submitting checkpoint: status code %d", resp.StatusCode)
	}
	return nil
}

// mirrorAddEntries posts an entry package for [start, mirrorTestSize) to the
// mirror's /add-entries endpoint and returns the raw cosignature lines.
// Passing start == mirrorTestSize sends an empty package, prompting the mirror
// to re-cosign the current checkpoint.
func mirrorAddEntries(prefix string, start int64) ([]byte, error) {
	// Binary wire format per c2sp.org/tlog-mirror:
	//   origin (u8 len-prefixed) || start (u64) || end (u64) || ticket (u16 len-prefixed)
	var b []byte
	b = append(b, byte(len(mirrorTestOrigin)))
	b = append(b, mirrorTestOrigin...)
	b = binary.BigEndian.AppendUint64(b, uint64(start))
	b = binary.BigEndian.AppendUint64(b, mirrorTestSize)
	b = binary.BigEndian.AppendUint16(b, 0) // empty ticket
	if start < mirrorTestSize {
		// The entire test log fits in a single package: u16 length-prefixed
		// entries followed by a u8-counted subtree inclusion proof tying them
		// to the checkpoint.
		for _, e := range mirrorTestEntries[start:] {
			b = binary.BigEndian.AppendUint16(b, uint16(len(e)))
			b = append(b, e...)
		}
		proof, err := torchwood.ProveSubtree(mirrorTestSize, 0, mirrorTestSize, mirrorTestTree)
		if err != nil {
			return nil, fmt.Errorf("error proving entries: %v", err)
		}
		b = append(b, byte(len(proof)))
		for _, h := range proof {
			b = append(b, h[:]...)
		}
	}
	resp, err := uptimeClient.Post(prefix+"/add-entries", "application/octet-stream", bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("error uploading entries: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("error uploading entries: status code %d", resp.StatusCode)
	}
	sigs, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("error reading mirror response: %v", err)
	}
	return sigs, nil
}

// mirrorSignSubtree asks the mirror's /sign-subtree endpoint to cosign the
// subtree [0, mirrorTestSubtreeEnd), proving its inclusion in the checkpoint
// backed by the mirror's own cosignature cosig. It returns the subtree hash
// and the decoded raw subtree signature.
func mirrorSignSubtree(prefix string, cosig note.Signature) (tlog.Hash, []byte, error) {
	hash, err := torchwood.SubtreeHash(0, mirrorTestSubtreeEnd, mirrorTestTree)
	if err != nil {
		return tlog.Hash{}, nil, fmt.Errorf("error hashing subtree: %v", err)
	}
	proof, err := torchwood.ProveSubtree(mirrorTestSize, 0, mirrorTestSubtreeEnd, mirrorTestTree)
	if err != nil {
		return tlog.Hash{}, nil, fmt.Errorf("error proving subtree: %v", err)
	}
	body := &strings.Builder{}
	fmt.Fprintf(body, "subtree %d %d\n%s\n", 0, mirrorTestSubtreeEnd, hash)
	for _, h := range proof {
		fmt.Fprintf(body, "%s\n", h)
	}
	fmt.Fprintf(body, "\n%s\n— %s %s\n", mirrorTestCheckpoint, cosig.Name, cosig.Base64)

	resp, err := uptimeClient.Post(prefix+"/sign-subtree", "text/plain", strings.NewReader(body.String()))
	if err != nil {
		return tlog.Hash{}, nil, fmt.Errorf("error requesting subtree signature: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return tlog.Hash{}, nil, fmt.Errorf("error requesting subtree signature: status code %d", resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return tlog.Hash{}, nil, fmt.Errorf("error reading mirror response: %v", err)
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSuffix(string(b), "\n"))
	if err != nil {
		return tlog.Hash{}, nil, fmt.Errorf("invalid mirror subtree signature: %v", err)
	}
	return hash, sig, nil
}
