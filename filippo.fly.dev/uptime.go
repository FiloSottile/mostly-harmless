package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"filippo.io/torchwood"
	"golang.org/x/mod/sumdb/note"
)

var uptimeClient = &http.Client{
	Timeout: 5 * time.Second,
}

func uptime(mux *http.ServeMux) {
	mux.Handle("uptime.geomys.org/ct/{$}", HTMLHandler("uptime_ct.html"))
	mux.HandleFunc("uptime.geomys.org/ct/24h/{filter}", func(w http.ResponseWriter, r *http.Request) {
		filter := r.PathValue("filter")
		if filter == "" {
			msg := "missing filter in path"
			http.Error(w, msg, http.StatusBadRequest)
			return
		}

		var queryThreshold float64
		if t := r.URL.Query().Get("threshold"); t != "" {
			parsed, err := strconv.ParseFloat(t, 64)
			if err != nil {
				msg := fmt.Sprintf("invalid threshold: %v", err)
				http.Error(w, msg, http.StatusBadRequest)
				return
			}
			queryThreshold = parsed
		}

		resp, err := uptimeClient.Get("https://www.gstatic.com/ct/compliance/endpoint_uptime_24h.csv")
		if err != nil {
			msg := fmt.Sprintf("error fetching data: %v", err)
			http.Error(w, msg, http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			msg := fmt.Sprintf("error fetching data: status code %d", resp.StatusCode)
			http.Error(w, msg, http.StatusBadGateway)
			return
		}

		var alerted bool
		output := &bytes.Buffer{}

		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			// https://tuscolo2025h2.sunlight.geomys.org/,add-chain,100.0000
			line := scanner.Text()
			fields := strings.Split(line, ",")
			if len(fields) != 3 {
				msg := fmt.Sprintf("error parsing data: invalid line %q", line)
				http.Error(w, msg, http.StatusInternalServerError)
				return
			}
			if strings.Contains(fields[0], filter) {
				uptime, err := strconv.ParseFloat(fields[2], 64)
				if err != nil {
					msg := fmt.Sprintf("error parsing data: invalid line %q", line)
					http.Error(w, msg, http.StatusInternalServerError)
					return
				}
				var threshold float64
				switch {
				case queryThreshold != 0:
					threshold = queryThreshold
				case fields[1] == "add-chain", fields[1] == "add-pre-chain":
					threshold = 95
				default:
					threshold = 99
				}
				if uptime < threshold {
					alerted = true
				}
				fmt.Fprintln(output, line)
			}
		}
		if err := scanner.Err(); err != nil {
			msg := fmt.Sprintf("error reading data: %v", err)
			http.Error(w, msg, http.StatusBadGateway)
			return
		}

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if alerted {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		w.Write(output.Bytes())
	})
	mux.HandleFunc("uptime.geomys.org/ct/add-pre-chain/{log...}", ctAddPreChain)

	mux.Handle("uptime.geomys.org/witness/{$}", listHandler("uptime_witness.html", "<!-- known-vkeys -->", knownVKeys))
	mux.HandleFunc("uptime.geomys.org/witness/log-list", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintln(w, "logs/v0")
		fmt.Fprintln(w, "vkey geomys.org/witness/test-log+c0787ff4+AeMb5VOzy60PTGdGmLPxOKGAa0jNyDGsgv2rnprGju1t")
		fmt.Fprintln(w, "qpd 86400")
		fmt.Fprintln(w, "contact https://uptime.geomys.org/witness/")
	})
	mux.HandleFunc("uptime.geomys.org/witness/add-checkpoint/{vkey...}", func(w http.ResponseWriter, r *http.Request) {
		// The path is either a full vkey (name+hash+key) or a short reference
		// (name+hash), which is looked up in knownVKeys. If it's not there,
		// the cosignature is checked for freshness without being verified.
		ref := r.PathValue("vkey")
		var name string
		var hash uint32
		var v *torchwood.CosignatureVerifier
		if strings.Count(ref, "+") >= 2 {
			var err error
			v, err = torchwood.NewCosignatureVerifier(ref)
			if err != nil {
				msg := fmt.Sprintf("invalid vkey: %v", err)
				http.Error(w, msg, http.StatusBadRequest)
				return
			}
			name, hash = v.Name(), v.KeyHash()
		} else {
			n, h, ok := strings.Cut(ref, "+")
			hh, err := strconv.ParseUint(h, 16, 32)
			if !ok || n == "" || len(h) != 8 || err != nil {
				msg := "invalid witness reference: expected name+hash or vkey"
				http.Error(w, msg, http.StatusBadRequest)
				return
			}
			name, hash = n, uint32(hh)
			v = knownVerifiers[ref]
		}

		url := "https://" + name + "/add-checkpoint"
		resp, err := uptimeClient.Post(url, "text/plain", tlogWitnessBody(1))
		if err != nil {
			msg := fmt.Sprintf("error submitting checkpoint: %v", err)
			http.Error(w, msg, http.StatusBadGateway)
			return
		}
		if resp.StatusCode == http.StatusConflict {
			// Might be the first time we submit to this witness, try again with
			// old size zero.
			resp.Body.Close()
			resp, err = uptimeClient.Post(url, "text/plain", tlogWitnessBody(0))
			if err != nil {
				msg := fmt.Sprintf("error submitting checkpoint: %v", err)
				http.Error(w, msg, http.StatusBadGateway)
				return
			}
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			msg := fmt.Sprintf("error submitting checkpoint: status code %d", resp.StatusCode)
			http.Error(w, msg, http.StatusBadGateway)
			return
		}
		sig, err := io.ReadAll(resp.Body)
		if err != nil {
			msg := fmt.Sprintf("error reading witness response: %v", err)
			http.Error(w, msg, http.StatusBadGateway)
			return
		}

		var cosig note.Signature
		if v != nil {
			n, err := note.Open(concatSig(sig), note.VerifierList(v))
			if err != nil {
				msg := fmt.Sprintf("invalid witness signature: %v", err)
				http.Error(w, msg, http.StatusBadGateway)
				return
			}
			cosig = n.Sigs[0]
		} else {
			var n *note.Note
			_, err := note.Open(concatSig(sig), note.VerifierList())
			var unverified *note.UnverifiedNoteError
			if errors.As(err, &unverified) {
				n = unverified.Note
			} else {
				msg := fmt.Sprintf("invalid witness response: %v", err)
				http.Error(w, msg, http.StatusBadGateway)
				return
			}
			var found bool
			for _, s := range n.UnverifiedSigs {
				if s.Name == name && s.Hash == hash {
					cosig, found = s, true
					break
				}
			}
			if !found {
				msg := fmt.Sprintf("witness response has no signature by %s+%08x", name, hash)
				http.Error(w, msg, http.StatusBadGateway)
				return
			}
		}

		t, err := torchwood.CosignatureTimestamp(cosig)
		if err != nil {
			msg := fmt.Sprintf("error parsing witness signature: %v", err)
			http.Error(w, msg, http.StatusBadGateway)
			return
		}
		if time.Since(time.Unix(t, 0)) > 1*time.Minute {
			msg := fmt.Sprintf("stale witness signature: timestamp %d", t)
			http.Error(w, msg, http.StatusBadGateway)
			return
		}
		if v != nil {
			fmt.Fprintf(w, "witness signature valid, timestamp %d\n", t)
		} else {
			fmt.Fprintf(w, "witness signature present but NOT verified (unknown key), timestamp %d\n", t)
		}
	})

	uptimeMirror(mux)
}

// knownVKeys are the vkeys that can be referenced by name and key hash in
// the add-checkpoint URL, e.g. witness.example.com+a3e00fe2, without the key
// itself. This keeps the URL short enough for uptime monitoring services even
// with ML-DSA keys.
var knownVKeys = []string{
	"witness.sunlight.geomys.org+7c818224+Bjxj12cgsYOTh1+r8s55lr2RwhWT8GZ//JOJJlE9nmN4X3Hk8RcYPl7All7qbqgI6vEX1OaF/ysrSOJHJnlm+1DdovpJpIyhpzzTk5I/A2gX50sATyLYbfEKA9ogHVcLP+GcyOB9grF/HuqipZSV2tDFPy8QKO4sRSyLnqOmUg36ya14Fvk/hYMeX09wSgfBThmCiuJUmi88FZxNpR51B4oyCrkNHaWHuRQnstuzNv8qcXDfFk5MoFd+INk3/3VXKl+EZpABFrigUnRSBlTfqY9h7qNYrbZyeRhhoY+C5ouZMQj8zNLYSRH7qtsCfCJgtbO5JQ0GRUHfeRELB2ZIU6EpvRPtdAtdCjpXifPAzcKs+RJXst2DCpRBD1fgGg8LJu/QxL7WESJkgSGW5dWqoS878XDXLk7V/MCm3q/ieag3jOrkZpJneXOub9wzKZg/Hkz9i3q0h+T4dP5KJ/Ew5hlVmxrE9IjcS4VoG0Wha9fwddw+n9ULgqWONyOOH/b1aj4h8R3WpBcIXX+aE8Z3U9KuNNevl51VDZTo9lPkA7a+PFfLB7uCABSuVcw8wlER9ia1yV5kAN/FjAQPP0bV/51xT3QPz/VX8OysOY3SgffXJLBm+RdVGHje+MjyMT5hbdBdnKg5SIBvLvtOl20lxvZVEzN3goT5EoyuQgwSixABZUcbyNRc2D9IaJoshlvYRqRISw+M+g2LlwoYMQWWj96PXpoZU7HdmAlZvoyDacIVIx7v8rz2PM9E9aMQoE06Wd/MEKqHJ7rMS6BXYceTO//Ug1he8h+HAtsszS7CvVSdf/uQKGWR/+foxQzNmfp/k1ef2xOkGNfa1T7L1bKQ/DexTro3pWpz4ssbYb23Mpriyxskwoapjwyij1MFk9b1d0KfsVLwI/Zo+J8tV+F2Kd3X0uu7KhPMkQLD4TSqAmhyZd/UC0UCxPLu4lRfjXFq6esav9PnrM2KcBNyBJAWmgeyi/6BV8xt/sKXGeHSGCZIbrlSeIIxjV6g4+Cv0bU/RJR+dVV7PUtp83wPZv+8l3th45v84nFiQQZSoHSQHzh2YcYDUZyK/0ozYWeLHejK0/funeGUXA0wx/4gdt22UIH8aTbc3iWwyVKOJlgLbZY6NYCcqdwpqWs0//GKEDPN29dFFnDsm2wq3jKOBh1BnTQfNli1RqI3UXmvBGzPjnT0ZxMqtoDGzpmYl8hw+Zj2R/HYYddQGWwR/x4En8vShDdAWbAmcophzSXhQOc26uH4+AnrpW2V8Fh0+z1ceYZZvKTIrkmnKu3+OJPDrjlRxxLVGewTjLd+K9SgU1SDiCScOZm6Kn3lKun2F7QwE2ne/Fi9B5cG0QgnT7yDTPzriQIBE2E05+1kFXOlCUquKniOFzTPLUxBU2Yr/QFG7koR8fulZ+AizqnZ4AdQufzaiYqmfrGIHXLOtvlDNDKZnBJtK6oLqpQZXwd2SsJfnCxqe0b0JGWMLs41Y7IdNWFDIF3vH3xZRZ2h2Ly/kqeCU22DTPwNbMILm0Z12+gAzIB1E5JzEKU9PkDprvFNzAMA3QokM1zn4IquVZzvFucCmmhHYJA77nqHlKVUrtLJAeo7/HmGcIPnWiUghrog8xlldL4uiB3mlcPGVfYABq08vyz3t66tDR3pbZjOj3XvTA85UTIRQFqUrg7QnA+LO3sQj3/jOmtQUCDq2D8xrP8K3gMzBEQFTmYzfwDbw1eKyG67D8WzUnro4SWY+uju34x/VYg=",
	"witness.navigli.sunlight.geomys.org+6bc44249+BvKbJzZZb2L5kdgqACS68/hxJoQQ88Zhp7esVL81HYRPQAurY9cfky201kuNm1oSO71BiNPWC8oNHunBo/PnRD/eWIuu/ZPIsiG0Cq9xg8dJsoKuQGXJ2Hu1QLBoyFWUFWAtmURCRi5bXFYJjVy4fFFh5ClS477HTy7av3C6VvnOdYTH1jISdXyIblBTWkQEq24gMc2JZKiS5YleWbXjlVuDKaU3yQjDhyWTd8AZuCvrcC9rE8wOZ7etpkAEf2pPINQ4LnMEHCWTuEE5NZwGWwqcekXvNQvv1jjfWQkhSzXbFvbLmifpWxRFrHn9OSEPGfaCksRUvKoTZzOrIPuFAhAraDIXX0DLwc7xY9hcg2lGpCaDoOXoyAS6m4wGiqerd0kLjFitkgJ7A/tpIcO+m255eyWnZwrevWaFgx+xwN7OjdJTlGMK9Qgd7QJW1Qilmt/h1SqZGpithCfje+/MiUea2eyTKbPBCf5c206/5Axu789uL1v22XZRO5tfDPLpU5lTPYdD0dt9M4I02G/2mHsZ43dbcsSYe0i+oM6GgIV0CoTx833GJMCjOOZbo3Qmlxwf3QFhkwGtc/db16iDfCW0U2NINxuSyDGahEIudOyNldfh+oe3tLyICiNGF3kGRQ1MRLD+e6AakJsjat9wMgjORHWx1rE7r14wCZtxFkSjOjSMpN8DiBXtGySSnWv2jKWnYnLPYhdqTJMEAZLLtd5Elaq+DukrJfmR5Jx348lx0E8AjALfg1oYQSCBKYlUN7h4kJhZhYGu6ahVPp1OBlA+DuBfoMtE6IiTfm11LseSOyNOtNTFe5V508Dw/APhoKuxy0mTAmEDmPnXTBvHhX1PVhl1qHTmfNhpukzxBRPKzsVN7y/FuJuqrX208k7SihRJGtDsXkQK/cFzTmSGvyHEKK+IHoKFpRK0dxEV6muqPJEEzehwZrJ7Rz0ZfkjuKVCiP98md+yD+r7GD2BjIb3IEzhrsbf5Ak7f5NImP4UoL6vy48ZfwmEo6tvn6StSVd912GYobRKHzboTBhUIn8c93VIX7PAQ64exm4l9wUBr3KMzHuykTW9m7C1xw1+Oqf3PGWN9rLHXNMPaR08xnImkTd+W74ls1sHH1CzJiNJB5QZg44zCajgL131L9G62AuTth/zJeGovddDU1m7N3i+e2Qz/omDKILlfUtcwPyyWeSvW/XX0ECFp/o9cDh/l6S5mcaT2Mtiiyn+owXl4Mx85Yppi2ZvVpZudLyhM0AGeoDdRRlfdeaJsvfC7pzBKzbj/1CKs7Ts962kvpCoDyZ5rMBK5PhFLvNXhl9ntKSTIAqUoM3vPgouzrA57Y9G5cWEJ741G4siABCFedWcDKT5zXKO682fncspp2MLjGCqNEWbSRRJ957q/W5mUyI1sDiXsKaaxGq0Xg86qu1AaEd7EBgOLj3i762ANsbZqtButkOdGD+MVeELpgNiOttWPW6Xq0ERM5NcJgezQJghy+y7IKf6zqrud4Ql6pklvjTuzCeLVsfpWQsqfgF4W0ZADldLfPCJIDBby1sxjh32i6hIp2R7QC6Mp87k9PAa5fiFDOqJXqDtGLxKPKu6UPdvbJHfHx4M37F6mfQnst4Bkjgf0kLGkW9isZ7bnids+QclIgfKFjZ5mD+ekGKo835+G44y7zAauKZzj8nBiNMSYwdAEMn6TYHciHn1VyetNEtzSMHInsV30TOnahKfkNgvAuNCuxrIyNvFHCw9t3vRr/J0=",
	"witness-golf.sunlight.geomys.org+285a8d9f+BmXb1ItjzDOpqzbdlBDvu5HD+lM3cZMMdPpnBsskhj99lnA4KDncLD5ck/YXkOgNjani4pFnX4PFKtM5WefU/+3TQv4qyOpXtUVLsExml5qdmiqwaMYb7Oz8WPntgJ+PWLECCOQWhMdgvj50O2MdbaSHZI74MrE2ARVcxalUf16awdvwZD8qLVgZATxMP56NtEmbRmRIHrakSzHLL93iM1RElqjoBW7njk6sBgUpHrY6ljMXRvrL2rLBlZj7zZ6pz6NoKR5fYhw63YAPLTBwf4m2YarWtcPZ7gNHN/4n9I5LheySxcu47cKsOdzKCIsa9+sXbZUEbKW1CBu8Tl3nd/MuPKC/5F3zccaUFURZlqgnS1PKOqeCc1xuXnnUOmulYJbMPosYMmSuxqbuO56q+haO4ZsYYlBeeslN73EoKW2iF7CDxtQCWwBrnKn2WZxf5/3EVTweL4kYXZ+G4DmJkfGHlyUJj/dJRi0V1rj/F8sFLwZNRc/LoNBqhY+CJw5+KdItNVBM3RTNQFoGwAa9oTFAIfBJA2qjlJQ1L1NxxfD1G6MwUvOkDeZpghyVU1fDiyeKdsfxtWBlOeJYd64v2el/Z2CqegQaiWTw5rbWz7EPxNs0f/z2Qg7V8x9warJW7o0ta1YR4MvIUKJy2aIy3kE/94qBF2ai95j9wkazIPxZJjBVjKz+mHGsRw5yH6zC22xD4NLulD9IBWGsbpPL5WGLfVdcYyjelLLdFcwNogAwr25bQHRrW51WCdfxfJp0XubgaXKhV92LyQ5YEwe7YDMi+aOZBaI73Y6Tg7oxsXRTyUBUR6vU0vtkfrWI1PkI35sdK7bDBbZNsPQ0tbtM4MhJIcwUzv8sPnrZMpu7w+LVgvAxhIbd49ITjRz0JA8NomcHX0zCvES/hVtAZmQoH2K4cYTrCX9wbg9jx9Vz02cX5szL6UIf6W0fOI4h8cjTsI1lw/U9rDJxmIfVIatkvLkmJHqzOBfDFe7nY7ASrnMTqr3Ei08eiRVvLgLkqgWyekb1x4GnaOE1OrumCrP1b9dPDQF9XUPZWHRqq4S0lhlGVs0FnykXTRxxF0tF2NrR+66J9z4HFX5PX+4MiwmX/E0Bs6TM8Yr2/loVF4ipzXsKkDI1wfid5i8Xx3PRBtbhFUQ87Oytjyu5L1cdXbhy/iDFBUN5bJ2WEubbKm6f35NAuXdW355B2p6iksgqacARu25vTHDIL26AVT80J18CrJ0Loq1Q3IYIPGWSlS5Eg2mOM2M4JGIPPJEv0+QJ/t+y5+hrjlJNiDbdwtJIUIMv/Gk+NQb2arRahhDzrraqG7VK7yme6B3u3CeNwyrgrfbQXSE4Ikq8HevZcUKuwHWJmeHdjxB1fDVWzDYJoXzLxiXL95iE9esi65I/eFaeL43Rw6Uxu0draErdZTuLnMbRKDw0U4rab5oJIf/AboJmeu7xLCAXP0I9c++S8Ko0djwdsJHRovP9pbRA0zC/Q1Km9gaG5tuzmn+CAH0FuK0Egpx6sIXNpC/hMFDz2Oq/F6mqtxel6DYDfoA6Eim3jqfjtDQfrpCPVrbiA4Cj/zuI2Alb5EJDnWWXY8eunVAJz+P9h0F4ththRna1mvpmh7k00R7UzKfcZdClh9nE65T21RUloSfwV6k/A3Gz7+uUKMr8f6tjfi66DOSxZAsquwG7yoiaGxY7dP3o8bZeXQLcXq3bvO9/LtS6PshWNi/WQX40rAWLTKU1XbjtibbqwudbB6k=",
	"witness.loreto.sunlight.geomys.org+1dfe2dc3+Bq8yIsX35LJEB5zCzjse6h8pAK+8l/4QYZQpZJnQV44NHUmMQ4hESiXYjUv2aOBrt5xTir08o8/p5bn+l0UV12zB+WqlIRV2kSX9iZ/fzEGmV2gabLYiG0GsRC+J++rPBKiMSDDrRbm0kQ4BRhyxwZwo9fK3u5IcVweLaiOTZWxvPwALR2LduUzKitC3j/IrONj9FDiqwN/Z1jIbBIXj9XakCbsOSGDK9SwD7UuBe4QwvmTxgqBm9zW1i2+UNJkyeSKnQp7tf2HFJSeWMQpvuyVac+mjLj6fqfefWWUNPVJEqITBOypbA9FhKSS8mhBIdrq+K1dZmuzofgTbrcC2xH5NwLztcmm9xoZbQsHlPnIRie6t0pQkas0SnqZ95D9gBQku0sj5U6yh35nIseg3gU7632B9l17i8oai3Hk8QH/E2wiJOBH8vcTDocykgu+39t1nWa3v8krF8dwgVCEhKyVW4zvMR3hNOe+uD4XiwIsZ+26tM8xV7ZHJPSgL40lhu/kSyLyeDi76HyxeZIYIMgmxeN0nyCOmz+dMpn076OJ0khjlmVb4ixeIe13xnZX8FVEeHNYHwHOtdq9W/2z6zQOn5LFFYLN7F4zayPTnXc0105DITBNunbb+RiO3hRS2E6v6fVWfCzokYsRbqi/MH3xijScHb4OxjgcKvOKs+Fp3iMfJC9yFS/X6MUfaJynnOT36TaZ6PxYJWECz5rnzCersvccdm3rXFyhd+p3G34yQI6xlqCR7eEytSalEHELmIh3zRmQZSoStMupdlBc5xQiZjXvRb1HNGf7+1zhfzkiOjVjnyxU76ahYPzsL2mONbLXMXYuW16f50Uk4dTuqG4ggPWGM69YCK/lm0ojN1yZdQcdOOi2KeY1iccA9wsjaBuhfgddysT5vnXJ/YsRZLXY9xYiCx/4rqSxBkHv1fK+/F8P7ZjuFi1LC0p5PNSDsvh3ecGGQ/IoXHiytG69RbAQmm+88p7GYdBiWgwkP+Bchh8nbIrRZNve+KPd4ByUfKgi6GQj35gHbm7wseZASlESMMZJh3v1aNhlPOaYb2qFiy6dl/i0mQEDEXJACVSOqYMeXWxr8jmuBjeQl5bKlOnTQQkFJJWlMVf5DdHJg3GNeTdMxa3h+c3XdZ7xVrphrJ/GxUkXJdFrpBPjhhI1BnO7H8XXoc2B61gCJp8klDMdfnLNCDhyBxsyKvAZTH9yHNCYEJ21IYEhnJQ/v+lzd6WvaYGJ/B9m41gk2wp9nffws70dfNFCYJkaSyTliLsLJE7Fkplb5oEH530V8UPDZ7HF6A/E5GLoLMxN7xd/n1PuAOQLxNF1YvqDcG6cmJnYnoi7T7pn4tBDSVvczO9K9ypyWiS6FAEKAvJvuAG8AiymH5chSmLoRxIu3sgdVtu3joDziiU3mQwaC/zaoAzouCsrnQ6GmkTcyFvwVinWUwIcf7vDszqzz+fCy/RyF5XfaxYJjYAUlfuMMC4akPJgYlFb+JIMKdMBUokSgt5+Sj5pnqpzN70XVX45i0fScMKvSvveoM0u5w/QqiDEoF2CfmeUNpi2X4qZYHsY56wqE/qpLS9mNQPLEm7GiRY5HOpZEs9vmEzeE3NMJgdS5ZvddDsiO3L1pR90ZgYPMMhpONKSVMTiramy72/0pDZAoV6YUJIHBcovIuatmgYJz5K+ius/f5Q7r15TFoZ3LcCYmV30YRjeJGbz6JZrPXbgLXvNZDOMdBAvpnuJ8xvffStWb8HQ=",
}

// knownVerifiers is knownVKeys indexed by "name+hash".
var knownVerifiers = func() map[string]*torchwood.CosignatureVerifier {
	m := make(map[string]*torchwood.CosignatureVerifier)
	for _, vkey := range knownVKeys {
		v, err := torchwood.NewCosignatureVerifier(vkey)
		if err != nil {
			panic(fmt.Sprintf("invalid known vkey %q: %v", vkey, err))
		}
		m[fmt.Sprintf("%s+%08x", v.Name(), v.KeyHash())] = v
	}
	return m
}()

// listHandler serves the HTML file name with the lines as a preformatted list
// in place of the placeholder.
func listHandler(name, placeholder string, lines []string) http.Handler {
	content, err := htmlContent.ReadFile(name)
	if err != nil {
		log.Printf("Failed to read HTML file %q: %v", name, err)
		return http.NotFoundHandler()
	}
	list := &bytes.Buffer{}
	list.WriteString("<pre><code>")
	for _, line := range lines {
		list.WriteString(html.EscapeString(line))
		list.WriteString("\n")
	}
	list.WriteString("</code></pre>")
	content = bytes.Replace(content, []byte(placeholder), list.Bytes(), 1)
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", "text/html; charset=UTF-8")
		rw.Write(content)
	})
}

func tlogWitnessBody(old int64) io.Reader {
	return bytes.NewReader([]byte(fmt.Sprintf(`old %d

geomys.org/witness/test-log
1
BCml5C32yqMcl0gjTrcSOeNVx59oPnSdytBzDGBO5k0=

— geomys.org/witness/test-log wHh/9BPsoBNr2x0Ol3qPBYasIN0HI2ZiBg5ac0v3LQq/7F+YO7U4oWbDeJn1VaWVrlbSEM30Gr7WWYQjj2SBxRoJ/Ao=
`, old)))
}

func concatSig(sig []byte) []byte {
	return []byte(`geomys.org/witness/test-log
1
BCml5C32yqMcl0gjTrcSOeNVx59oPnSdytBzDGBO5k0=

` + string(sig))
}
