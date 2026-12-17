We're excited to announce that [Geomys](https://geomys.org) is building a public post-quantum certification authority (CA). We're calling it **Magnolia**.

Magnolia is operated from Europe, and will make [Merkle Tree Certificates](https://datatracker.ietf.org/doc/draft-ietf-plants-merkle-tree-certs/) (MTCs) available globally through [ACME](https://www.rfc-editor.org/info/rfc8555/), without requiring a separate sign-up. The certificates we issue will be free forever. Our goal is for Magnolia to become a built-in option in widely used ACME clients.

If you are the developer of an ACME client or TLS stack, we already offer [some experimental services](https://groups.google.com/a/chromium.org/g/mtcs/c/7Xz6gkc2KJs/m/1-ByDszZEAAJ) you can use to test your implementations, and you can try our certificates with [Google Chrome Canary](https://googlechrome.github.io/chromerootprogram/cqrp/testing/#how-do-i-enable-the-testing-root-store-in-chrome). If you are a website operator, we’ll have something for you soon; in the meantime make sure you know how to update your ACME client and TLS server!

{{ subscribe_form }}

## Why now?

We live in *interesting times* for cryptography and the internet. We need to transition to post-quantum algorithms, and we need to do so [way faster](https://blog.mozilla.org/en/mozilla/post-quantum-transition/) than we anticipated following [drastic progress](https://words.filippo.io/nsa-advisory/) in cryptanalysis of classical asymmetric cryptography.

However, post-quantum signatures and public keys are much larger than their classical counterparts. For the Web PKI, simply substituting them into today's certificate chains and Certificate Transparency systems would impose significant bandwidth, storage, and operational costs. All major browsers indicated that they consider Merkle Tree Certificates to be the way forward, instead.

Merkle Tree Certificates are a new generation of X.509 certificates designed to make it practical to migrate authentication on the Web to post-quantum signatures, despite their almost ridiculous sizes. A traditional ML-DSA-44 certificate chain with CT would be about 13.3 kB (!!) bytes; an equivalent MTC can be as small as 2,300 bytes.

Now, to make this transition happen, we need MTC CAs. Hence: Magnolia.

We won’t commit to any specific dates for general availability because no one would believe they are realistic, but we measure time in days and weeks, not months. We’re prioritizing rapid rollout at the moment, but we also have plans to push the ecosystem towards stronger technical assurances in the longer term.

Our ambitious timeline and long-term security objectives would not be possible without our partners at [Crypto4A](https://crypto4a.com/). Their Hardware Security Modules (HSM) are the most advanced we have encountered in terms of post-quantum readiness, from key backups to the necessary FIPS 140-3 Level 3 validation. We are particularly excited to use their post-quantum attestation capabilities to provide cryptographic assurance that our keys have been securely and correctly generated. We also look forward to collaborating with their team to develop stateful transparency log-aware signing, to prevent *even a compromised CA* from concealing certificates from the MTC transparency log. We’ll be sharing more technical details on this front in the coming months.

## Why us?

Magnolia sits at the intersection of work [Geomys](https://geomys.org/) already does. Our experience in cryptography, transparency, compliance, and internet infrastructure operations makes Geomys a natural home for a public MTC CA.

Geomys already maintains critical cryptographic code in the Go standard library. We're also no stranger to compliance and audit requirements, having successfully delivered the [FIPS 140-3 validation](https://geomys.org/fips140) of that same code (and the first ever FIPS 140-3 validated module with ML-KEM support). We already build and operate public transparency infrastructure, including a [Certificate Transparency log](https://tuscolo.sunlight.geomys.org/) with best-in-class availability, and production tlog witnesses for [Google's transparency log witness programme](https://witnessplz.transparency.goog/).

This experience makes Geomys eligible to apply as an MTC CA during the early [Phase 2 of Chrome's Quantum Resistant Root Program](https://blog.google/security/cultivating-a-robust-and-efficient-quantum-safe-https/).

To build Magnolia, we assembled a team of WebPKI and internet infrastructure veterans:

* **Filippo Valsorda**. Filippo is the founder of Geomys, a co-author of the Merkle Tree Certificates specification, and a maintainer of the Go cryptography standard library. He designed the Static CT API, the new version of Certificate Transparency, and wrote Sunlight, the Static CT implementation used in 48% of WebPKI certificates. At Google he led the Go Security team, including co-designing the tlog-based Go Checksum Database, and at Cloudflare he implemented and deployed the early versions of TLS 1.3.

* **Daniel McCarney**. Daniel is a systems security engineer and a maintainer of the Go cryptography standard library and its TLS implementation. He is also a maintainer of Rustls, a high-performance Rust TLS implementation, and a contributor to upki, a new effort to bring browser-grade certificate validation to more applications. He co-authored the ACME protocol (RFC 8555), worked on its first production deployment at Let's Encrypt, and helped get ZLint, the X.509 certificate linter, ready for use at internet scale.

* **Ryan Sleevi**. Ryan spent a decade on the Google Chrome security team shaping modern WebPKI policy, representing Chrome at the CA/Browser Forum and serving as a peer for Mozilla’s CA Certificates module. He helped establish the Chrome Root Program and drove major improvements across the Baseline Requirements and browser root policies, including SHA-1 deprecation, mandatory Certificate Transparency, stricter domain validation, and shorter certificate lifetimes.

* **Ben Cartwright-Cox**. Ben is the founder of BGP.Tools, an industry-standard tool for internet carrier network engineering and analysis. He was previously at Cloudflare doing SRE and Security product development, and developed the physical infrastructure for a leading UK bank. He is also a reviewer for the IETF BGP Directorate, a co-chair of the RIPE Routing working group, and develops RPKI ecosystem standards and software.

Lastly, we’re not doing this alone. We've recruited a technical advisory board bringing together decades of PKI, HSM, and transparency log experience. Magnolia's technical work is advised by:

* **Andrew Ayer,** the founder of SSLMate and a WebPKI security researcher. He has reported over 60 certificate authority compliance issues, and his work has prompted changes to ACME and root store policies.

* **Cynthia Revström**, who folks may know from her various X.509/WHOIS/networking projects, such as using a Nintendo Switch console as an Ethernet switch. She is also involved in the RIPE community and was one of the early adopters of delegated RPKI, combining routing security with PKI.

* **David Adrian**, a contributor somewhere between a security person, a startup person, and an academic. Most recently, he was the lead PM for HTTPS and PKI in Chrome. Previously, he founded Censys and used ZMap to write a lot of papers.

* **Richard Barnes**, an independent security researcher who enjoys securing core Internet stuff.  He was part of the team that started Let's Encrypt, and led the development of important Internet security technologies like ACME, HPKE, MLS, and Web Authentication (i.e. passkeys).

* **Ryan Hurst**, who has spent over 30 years working in security, with experience spanning defensive security, operating systems, digital identity, cryptography, and networking. His work has focused on designing, building, and operating security technologies and infrastructure used by billions of people worldwide.

## European infrastructure for a global public good

The Web PKI is critical public infrastructure, and Europe should have strong, independent operators within it. Meeting that need means more than hosting in European data centers: operational control, key stewardship, policy decisions, and accountability must also be rooted here.

Geomys is building our trust services operation in Europe, *on our own hardware*, and under a European legal and operational framework. Geographic and organizational diversity make the Web PKI more resilient, reduce concentration and single points of failure, and give the ecosystem trustworthy choices aligned with digital sovereignty.

## What comes next

In the coming months we'll share more about our technical designs and roadmap. We plan to run Magnolia with radical transparency, technical and operational.

Merkle Tree Certificates are an opportunity to leverage transparency log technology to increase assurance while reducing the amount of trust necessary in individual CAs, and we intend to take full advantage of it to help make the internet more secure.

We will also provide commercial services to other CAs, to ensure long-term sustainability without having to charge subscribers or rely on donations.

The post-quantum Web PKI needs multiple capable, independent participants. We're excited to build one of them in Europe, and to make it available to everyone.
