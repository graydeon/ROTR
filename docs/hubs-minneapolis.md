# Minneapolis, per hub

Every retiming result so far is a city average. This page breaks two of them down by hub, on days the search or the offsets had not seen, to see whether hubs with large savings hide inside a flat average.

**Hub.** Hub stops (see [Minneapolis](minneapolis.md#transfers)) joined wherever the hub rule links them (150 m), so a transit centre with several gates is one hub. 191 hubs had hub connections. Most have 1 to 6 stops; downtown Minneapolis chains into one hub of 47. A hub is named by its first stop in `stops.txt`. Only hub-tier connections count, with predicted times; positioned times are not used.

**A gain holds** if the hub is better on at least two thirds of the test days and in every test week (Monday to Thursday). Hubs with fewer than 20 connections with predicted times a day are left out (38 of 191).

```
rotr-opt trips ... -load MOVES -by-hub HUBS.tsv        # or -load-routes OFFSETS -max-move 15
python3 bench/hubs.py HUBS.tsv 20 [--md]
```

## What was broken down

| Result | Valid timetable | Chosen on | Scored on (unseen) | Hub connections a day, with times | Change, all hubs |
|---|---|---|---|---|---|
| Single trips, ±3 min, hub tier, plain objective | No: no vehicle limits | 31 days, 8 Sep to 29 Oct | 19 days, 2 Nov to 3 Dec | 185,664 | −0.100 min |
| One offset per route, strict vehicle rule (0.4.0) | Yes | 2 to 5, 16, 17 Nov | 13 days: 9 to 12, 18, 19, 23 to 25, 30 Nov, 1 to 3 Dec | 188,797 | +0.011 min |
| One offset per route, no vehicle limits (0.4.0) | No | the same | the same | 188,797 | +0.005 min |

The 0.4.0 offsets were chosen on street transfers, before the hub tier existed, aimed at scheduled waits. Here they are scored on the hub tier on the 13 days of the single-trip test period that were not among their tuning days.

## Distribution

Change in actual wait per hub, minutes per connection reached, unseen days:

| Result | p5 | p25 | Median | p75 | p95 | Hubs saving 0.5+ min (of them holding) | Their connections a day | Hubs saving 1+ min (holding) | Hubs losing 0.25+ min |
|---|---|---|---|---|---|---|---|---|---|
| Single trips | −0.416 | −0.156 | −0.060 | −0.010 | +0.042 | 7 (6) | 1,216 (0.7%) | 1 (1) | 3 |
| One offset, strict | −1.164 | 0.000 | 0.000 | +0.227 | +1.671 | 14 (11) | 2,226 (1.2%) | 9 (8) | 33 |
| One offset, no limits | −1.472 | −0.274 | +0.005 | +0.346 | +1.704 | 27 (17) | 4,257 (2.3%) | 14 (12) | 46 |

**Reading.** Single-trip moves spread a small gain over most hubs: the median hub saves 0.06 min, and only one, Normandale Community College (211 connections a day), saves a minute, on all 19 days and in every week. One offset per route does something else: it trades between hubs. Fourteen hubs save half a minute or more, most of them on every unseen day, mostly where two infrequent suburban routes meet (Ridgedale, Foley Boulevard, Northtown), but 33 hubs lose a quarter of a minute or more just as steadily, and the city does not gain. The hubs that gain carry about 1% of hub connections.

## Single trips: top and bottom 20

Not a valid timetable. Minutes per connection reached; missed in % of connections with a known outcome; stranded summed over the 19 days.

**Largest saving**

| Hub (first stop id) | Name | Stops | Conn./day | Before | After | Change | Missed before % | after % | Stranded before | after | Days better | Best week | Worst week |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 56725 | Normandale Community College | 1 | 211 | 15.07 | 14.02 | -1.053 | 4.68 | 5.06 | 2 | 2 | 19/19 | -1.654 | -0.552 |
| 14727 | Co Rd H P&R & Mounds View Blvd / I-35W | 1 | 37 | 29.29 | 28.42 | -0.878 | 1.55 | 3.72 | 1 | 1 | 14/19 | -2.076 | -0.247 |
| 56775 | Northtown Transit Ctr Gate D | 5 | 226 | 25.23 | 24.37 | -0.865 | 3.94 | 4.51 | 8 | 8 | 19/19 | -1.081 | -0.566 |
| 53222 | Starlite Transit Center & Gate A | 2 | 496 | 28.47 | 27.71 | -0.755 | 7.57 | 6.47 | 21 | 21 | 18/19 | -0.913 | -0.690 |
| 41157 | Ridgedale Mall & East Entrance | 1 | 24 | 39.70 | 39.14 | -0.557 | 0.44 | 0.44 | 0 | 0 | 18/19 | -0.723 | -0.041 |
| 44101 | Winnetka Ave N & 42nd Ave N | 4 | 195 | 30.46 | 29.94 | -0.521 | 4.85 | 4.12 | 21 | 20 | 15/18 | -1.067 | -0.013 |
| 40213 | Foley Blvd Park & Ride | 1 | 26 | 27.97 | 27.47 | -0.507 | 2.39 | 3.18 | 0 | 0 | 14/19 | -0.775 | +0.499 |
| 51367 | Aldi Driveway & Wendys | 3 | 52 | 23.81 | 23.40 | -0.416 | 10.16 | 10.06 | 0 | 0 | 16/19 | -0.556 | -0.077 |
| 51405 | Mall of America Station | 8 | 2169 | 19.53 | 19.15 | -0.376 | 8.10 | 7.88 | 72 | 71 | 19/19 | -0.420 | -0.300 |
| 57441 | Woodlane Dr Station Gate A | 2 | 195 | 21.87 | 21.50 | -0.370 | 3.54 | 3.52 | 3 | 3 | 15/19 | -0.482 | -0.259 |
| 13819 | Arcade St & Maryland Ave | 3 | 105 | 17.15 | 16.78 | -0.367 | 5.23 | 5.33 | 1 | 1 | 12/14 | -0.805 | -0.058 |
| 13207 | Washington Ave & Coffman Union | 2 | 1067 | 22.54 | 22.19 | -0.351 | 6.80 | 6.85 | 182 | 160 | 19/19 | -0.519 | -0.211 |
| 48939 | Coon Rapids Blvd & Springbrook Dr | 2 | 161 | 27.40 | 27.06 | -0.337 | 1.24 | 1.21 | 0 | 0 | 17/19 | -0.507 | -0.211 |
| 49660 | Minnehaha Ave & Forest St | 2 | 154 | 15.51 | 15.19 | -0.319 | 12.71 | 11.27 | 1 | 1 | 13/14 | -0.629 | -0.211 |
| 44075 | Golden Valley Rd & Winnetka Ave | 4 | 21 | 29.71 | 29.40 | -0.305 | 0.49 | 0.49 | 1 | 1 | 18/18 | -0.333 | -0.261 |
| 3573 | Mainstreet & 11th Ave N | 2 | 43 | 29.04 | 28.75 | -0.298 | 4.20 | 5.69 | 0 | 0 | 15/19 | -0.972 | +0.450 |
| 13211 | Washington Ave & Willey Hall | 3 | 1971 | 19.41 | 19.12 | -0.293 | 7.85 | 8.20 | 287 | 264 | 19/19 | -0.374 | -0.234 |
| 15885 | University Ave SE & 29th Ave SE | 3 | 68 | 16.17 | 15.89 | -0.273 | 3.95 | 4.33 | 8 | 8 | 13/19 | -0.517 | -0.118 |
| 1219 | Nicollet Ave S & 38th St W | 4 | 30 | 15.50 | 15.23 | -0.272 | 3.00 | 2.29 | 0 | 0 | 17/18 | -1.571 | -0.165 |
| 43295 | West Broadway & Bass Lake Rd | 4 | 153 | 24.68 | 24.41 | -0.270 | 1.90 | 2.52 | 0 | 0 | 14/19 | -0.720 | +0.055 |

**Largest loss**

| Hub (first stop id) | Name | Stops | Conn./day | Before | After | Change | Missed before % | after % | Stranded before | after | Days better | Best week | Worst week |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 52551 | Louisiana Transit Center & Gate B | 4 | 78 | 21.80 | 22.46 | +0.664 | 3.57 | 4.12 | 5 | 6 | 6/19 | +0.101 | +1.876 |
| 40247 | Hedberg Dr & Cedar Lake Rd/Greenbrier Rd | 3 | 25 | 29.14 | 29.57 | +0.432 | 2.94 | 1.89 | 0 | 0 | 14/19 | -0.306 | +3.220 |
| 47705 | SW Station P&R & Technology Dr | 1 | 89 | 18.58 | 18.89 | +0.306 | 3.66 | 3.66 | 25 | 25 | 3/19 | +0.040 | +0.518 |
| 42319 | Maplewood Mall Transit Center & Gate B | 4 | 339 | 19.62 | 19.85 | +0.233 | 5.49 | 5.40 | 8 | 8 | 0/19 | +0.131 | +0.389 |
| 1349 | Nicollet Ave S & 66th St W | 4 | 59 | 9.91 | 10.11 | +0.204 | 7.35 | 6.20 | 0 | 0 | 14/18 | -1.333 | +0.308 |
| 57019 | 7th St W & Lexington Pkwy S | 4 | 171 | 14.47 | 14.53 | +0.060 | 7.22 | 8.24 | 7 | 7 | 7/19 | -0.247 | +0.255 |
| 18617 | Energy Park Dr & Lexington Pkwy | 4 | 134 | 15.69 | 15.73 | +0.044 | 7.21 | 7.49 | 5 | 5 | 11/19 | -0.151 | +0.259 |
| 6767 | Co Rd 73 P&R & A Bay | 2 | 29 | 23.41 | 23.45 | +0.042 | 12.68 | 10.33 | 7 | 7 | 5/19 | -0.271 | +0.470 |
| 17628 | 46th St E & Chicago Ave S | 5 | 967 | 21.78 | 21.82 | +0.040 | 5.85 | 5.78 | 14 | 14 | 7/19 | -0.011 | +0.112 |
| 49141 | Market Place Dr & The Marketplace Ctr | 1 | 154 | 26.05 | 26.08 | +0.029 | 3.77 | 4.01 | 10 | 10 | 3/19 | -0.084 | +0.067 |
| 13253 | Franklin Ave E & 26th Ave S | 4 | 776 | 14.48 | 14.51 | +0.029 | 7.46 | 7.80 | 8 | 8 | 7/19 | -0.011 | +0.087 |
| 51821 | I-35W & 98th Street Station Gate A | 3 | 350 | 15.50 | 15.52 | +0.019 | 3.02 | 2.82 | 0 | 0 | 9/19 | -0.035 | +0.064 |
| 46713 | Rice St & Co Rd B | 4 | 93 | 21.41 | 21.43 | +0.015 | 5.64 | 6.21 | 2 | 2 | 10/18 | -0.767 | +0.376 |
| 40472 | Chicago & 56th St Station | 4 | 762 | 14.06 | 14.07 | +0.015 | 9.18 | 9.26 | 33 | 33 | 4/15 | +0.000 | +0.034 |
| 4557 | Veterans Dr & VA Medical Center Station | 4 | 353 | 8.85 | 8.86 | +0.011 | 8.22 | 8.01 | 0 | 0 | 4/19 | -0.038 | +0.039 |
| 15816 | University Ave & Hamline Ave | 5 | 249 | 13.37 | 13.38 | +0.011 | 5.52 | 5.52 | 4 | 4 | 1/15 | -0.031 | +0.029 |
| 12827 | Lowry Ave NE & Central Ave NE | 4 | 557 | 12.55 | 12.56 | +0.009 | 8.81 | 8.82 | 11 | 11 | 13/19 | -0.026 | +0.053 |
| 19434 | 58th St E & Sander Dr | 2 | 288 | 14.89 | 14.90 | +0.005 | 6.88 | 6.78 | 2 | 2 | 9/19 | -0.121 | +0.080 |
| 1624 | 98th St W & Penn Ave S | 6 | 771 | 14.69 | 14.69 | +0.004 | 2.50 | 2.58 | 13 | 13 | 11/19 | -0.026 | +0.033 |
| 56698 | Franklin Ave E & Chicago Ave | 4 | 765 | 17.15 | 17.16 | +0.004 | 10.76 | 10.53 | 1 | 1 | 12/19 | -0.115 | +0.096 |

## One offset per route, strict vehicle rule: top and bottom 20

A valid timetable (0.4.0). Stranded summed over the 13 days.

**Largest saving**

| Hub (first stop id) | Name | Stops | Conn./day | Before | After | Change | Missed before % | after % | Stranded before | after | Days better | Best week | Worst week |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 41157 | Ridgedale Mall & East Entrance | 1 | 24 | 39.72 | 29.94 | -9.780 | 0.63 | 0.94 | 0 | 0 | 13/13 | -10.915 | -9.270 |
| 3573 | Mainstreet & 11th Ave N | 2 | 45 | 29.27 | 23.64 | -5.627 | 4.58 | 1.02 | 0 | 0 | 13/13 | -7.541 | -4.187 |
| 40213 | Foley Blvd Park & Ride | 1 | 29 | 27.79 | 22.83 | -4.960 | 1.59 | 1.35 | 0 | 1 | 13/13 | -5.896 | -3.388 |
| 41184 | Minnesota Dr & France Ave S | 3 | 30 | 27.83 | 23.81 | -4.026 | 2.28 | 2.79 | 0 | 1 | 9/13 | -5.130 | +0.000 |
| 56775 | Northtown Transit Ctr Gate D | 5 | 213 | 24.85 | 21.11 | -3.745 | 3.75 | 4.43 | 2 | 4 | 13/13 | -5.301 | -2.973 |
| 49141 | Market Place Dr & The Marketplace Ctr | 1 | 161 | 26.03 | 24.47 | -1.559 | 3.64 | 6.55 | 6 | 5 | 11/13 | -2.900 | -0.430 |
| 12886 | White Bear Ave & Maryland Ave | 2 | 85 | 16.91 | 15.70 | -1.211 | 2.34 | 1.35 | 0 | 0 | 12/13 | -4.338 | -0.293 |
| 10037 | Fillmore Ave E & Robert St | 4 | 175 | 12.04 | 10.88 | -1.164 | 9.07 | 6.31 | 0 | 0 | 12/13 | -1.775 | -0.569 |
| 13851 | White Bear Ave & Larpenteur Ave | 2 | 85 | 16.23 | 15.20 | -1.022 | 1.27 | 2.55 | 0 | 0 | 10/13 | -4.290 | -0.051 |
| 14727 | Co Rd H P&R & Mounds View Blvd / I-35W | 1 | 36 | 29.52 | 28.79 | -0.728 | 1.95 | 5.18 | 1 | 4 | 10/13 | -1.608 | +0.240 |
| 11903 | Jackson St & 14th St | 5 | 137 | 14.42 | 13.69 | -0.726 | 4.45 | 5.60 | 2 | 0 | 11/13 | -1.598 | +0.332 |
| 13095 | Cleveland Ave & Ford Pkwy | 6 | 872 | 19.41 | 18.80 | -0.615 | 4.52 | 4.81 | 1 | 17 | 13/13 | -1.211 | -0.280 |
| 52894 | SouthWest Vill P&R & Great Plains Blvd | 1 | 33 | 23.20 | 22.59 | -0.609 | 3.98 | 6.09 | 9 | 13 | 9/13 | -1.165 | -0.018 |
| 17780 | I-35W & Lake St Station | 2 | 300 | 20.58 | 20.00 | -0.573 | 4.64 | 7.28 | 46 | 88 | 12/13 | -0.731 | -0.372 |
| 51821 | I-35W & 98th Street Station Gate A | 3 | 371 | 15.50 | 15.04 | -0.453 | 2.69 | 5.72 | 0 | 1 | 11/13 | -0.964 | -0.062 |
| 51405 | Mall of America Station | 8 | 2183 | 19.45 | 19.05 | -0.407 | 7.98 | 8.08 | 51 | 56 | 13/13 | -0.582 | -0.317 |
| 18617 | Energy Park Dr & Lexington Pkwy | 4 | 129 | 15.79 | 15.42 | -0.368 | 6.84 | 4.96 | 5 | 1 | 10/13 | -0.982 | -0.074 |
| 10705 | Dale St & Front Ave | 4 | 210 | 17.72 | 17.41 | -0.310 | 4.18 | 4.38 | 0 | 0 | 10/13 | -0.644 | +0.018 |
| 13140 | 7th St W & Maynard Dr W | 2 | 260 | 17.13 | 16.84 | -0.287 | 5.97 | 5.98 | 4 | 0 | 9/13 | -0.701 | +0.377 |
| 286 | Humboldt Ave & Winifred St | 3 | 111 | 20.79 | 20.51 | -0.275 | 3.88 | 3.33 | 1 | 6 | 7/13 | -0.549 | +0.506 |

**Largest loss**

| Hub (first stop id) | Name | Stops | Conn./day | Before | After | Change | Missed before % | after % | Stranded before | after | Days better | Best week | Worst week |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| 9676 | Inver Hills College & Shelter | 1 | 21 | 22.46 | 27.26 | +4.799 | 8.30 | 0.00 | 1 | 0 | 1/13 | +2.835 | +10.021 |
| 40247 | Hedberg Dr & Cedar Lake Rd/Greenbrier Rd | 3 | 33 | 27.85 | 31.07 | +3.214 | 1.63 | 11.89 | 0 | 9 | 6/13 | -1.518 | +4.552 |
| 12675 | Broadway St NE & Stinson Blvd / Taft St | 4 | 47 | 21.50 | 24.48 | +2.977 | 0.49 | 3.26 | 0 | 0 | 0/13 | +1.280 | +3.605 |
| 56725 | Normandale Community College | 1 | 227 | 15.67 | 18.52 | +2.849 | 4.51 | 1.75 | 0 | 24 | 0/13 | +2.160 | +3.847 |
| 48939 | Coon Rapids Blvd & Springbrook Dr | 2 | 172 | 27.42 | 29.35 | +1.928 | 1.12 | 3.23 | 0 | 11 | 0/13 | +1.272 | +2.350 |
| 50665 | Eustis St & Como Ave | 4 | 168 | 13.93 | 15.68 | +1.758 | 5.77 | 8.79 | 2 | 11 | 1/13 | +1.326 | +2.533 |
| 48260 | Margaret St N & Seppala Blvd | 2 | 54 | 16.16 | 17.83 | +1.674 | 2.14 | 3.99 | 0 | 0 | 0/7 | +1.448 | +1.823 |
| 12050 | Main St & 3rd Ave | 4 | 80 | 22.00 | 23.67 | +1.671 | 1.93 | 5.03 | 1 | 3 | 2/13 | +0.375 | +3.076 |
| 40047 | Dawn Ave E & 75th St E | 3 | 48 | 29.60 | 31.11 | +1.508 | 3.51 | 0.00 | 0 | 0 | 3/13 | +1.004 | +2.703 |
| 19550 | Douglas Dr N & Medicine Lake Rd | 4 | 47 | 29.25 | 30.61 | +1.354 | 1.16 | 2.97 | 0 | 0 | 0/12 | +0.882 | +2.221 |
| 41975 | 34th Ave S & American Blvd / I-494 | 4 | 655 | 19.70 | 20.88 | +1.180 | 5.06 | 6.33 | 11 | 1 | 0/13 | +0.545 | +1.590 |
| 42319 | Maplewood Mall Transit Center & Gate B | 4 | 341 | 19.62 | 20.63 | +1.007 | 5.35 | 5.19 | 8 | 22 | 3/13 | +0.031 | +2.202 |
| 49714 | Lexington Pkwy & University Ave | 6 | 250 | 13.03 | 14.02 | +0.991 | 4.77 | 7.46 | 0 | 0 | 1/13 | +0.752 | +1.339 |
| 57019 | 7th St W & Lexington Pkwy S | 4 | 159 | 14.70 | 15.61 | +0.908 | 6.54 | 10.89 | 3 | 2 | 1/13 | +0.076 | +1.306 |
| 43620 | France Ave S & Valley West Center | 3 | 40 | 23.86 | 24.75 | +0.891 | 5.95 | 0.00 | 0 | 0 | 2/9 | +0.277 | +1.301 |
| 44075 | Golden Valley Rd & Winnetka Ave | 4 | 24 | 29.81 | 30.67 | +0.857 | 0.64 | 1.27 | 1 | 1 | 0/13 | +0.326 | +2.218 |
| 57441 | Woodlane Dr Station Gate A | 2 | 182 | 22.20 | 23.05 | +0.841 | 3.21 | 4.53 | 3 | 8 | 3/13 | -0.111 | +1.440 |
| 13618 | Suburban Ave & White Bear Ave | 4 | 112 | 13.79 | 14.56 | +0.766 | 8.34 | 5.38 | 0 | 0 | 2/11 | +0.534 | +0.933 |
| 11180 | Lyndale Ave N & West Broadway | 4 | 886 | 12.12 | 12.77 | +0.650 | 8.95 | 9.70 | 11 | 36 | 1/13 | +0.465 | +0.840 |
| 5754 | Boone Ave & Aldi | 2 | 97 | 25.60 | 26.22 | +0.618 | 5.08 | 6.94 | 0 | 20 | 6/13 | -0.527 | +1.940 |

## Searches aimed at hubs (Part 1b)

The searches above aimed at the city average. Here the search aims at hub transfers with a hard rule: no hub may end more than 0.05 min a connection worse on the tune days, and the city average may not get worse. Hubs with fewer than 20 connections with times a tune day are guarded together as one group. Same split: tune 31 days, 8 Sep to 29 Oct; test 19 days, 2 Nov to 3 Dec. Each search runs on real delays and on the timetable alone (every vehicle on time), since the timetable alone found the whole single-trip gain. Control: the same search with hub labels shuffled between hub stops, so the guard protects groups that are not hubs.

Both bars on the test days (see [roadmap](roadmap.md)). Hubs that count for the hub bar are named on the tune days only, then checked on the test days.

```
rotr-opt trips ... -tiers hub -hub-guard 0.05 [-control schedule] [-shuffle-hubs] -by-hub-tune T.hubs -by-hub S.hubs
python3 bench/hubbar.py NAME T.hubs S.hubs
```

**Single trips, ±3 min, no vehicle limits (a ceiling).** Hub connections with predicted times, 15.60 min before.

| Search | Tune change | Test change | Missed, test | Stranded, test | Hubs saving 0.5+ min, steadily (share of hub connections) | 1+ min | Losing 0.25+ | Named on tune, kept on test (share) | City bar | Hub bar |
|---|---|---|---|---|---|---|---|---|---|---|
| City objective, no guard (published) | −0.154 | −0.101 | 8.21% → 8.20% | 9,698 → 8,919 | 6 (0.6%) | 1 (0.1%) | 3 | 7 → 5 (0.6%) | no | no |
| Guarded, real delays | −0.151 | −0.098 | → 8.21% | → 8,945 | 6 (0.6%) | 1 (0.1%) | 2 | 6 → 5 (0.6%) | no | no |
| Guarded, timetable only | −0.613 | −0.080 | → 8.96% | → 10,198 | 6 (0.9%) | 1 (0.1%) | 11 | 81 → 3 (0.8%) | no | no |
| Control: real, hub labels shuffled | −0.152 | −0.100 | → 8.21% | → 8,943 | 5 (0.5%) | 1 (0.1%) | 3 | 8 → 5 (0.5%) | no | no |
| Control: timetable only, shuffled | −0.617 | −0.076 | → 8.95% | → 10,162 | 5 (0.9%) | 1 (0.1%) | 12 | 86 → 4 (0.8%) | no | no |

Hubs named on the tune days and still saving 0.5+ min steadily on the test days, guarded search on real delays: Normandale Community College (−1.05 min, 211 connections a day), Co Rd H P&R & Mounds View Blvd (−0.88, 37), Northtown Transit Center (−0.87, 226), Starlite Transit Center (−0.76, 496), Winnetka Ave N & 42nd Ave N (−0.52, 195). On the timetable alone: Normandale (−2.77), Northtown (−0.92), Washington Ave & Coffman Union (−0.51, 1,067).

**Reading.** The guard changes almost nothing: the city-aimed search was already close to it on the tune days. Shuffled labels do as well as real ones, so the hub structure is not what the search finds. On the timetable alone, the search names 81 hubs on the tune days and only 3 survive the test days. It fits the tune days' timetable, which its guard cannot see beyond. In every run, hubs the guard protected on tune days lose 0.25+ min on test days (Louisiana Transit Center, +0.66 on real delays). Neither bar is met.

**One offset per route.** The same split, with vehicle blocks kept; five searches: real delays without the guard, real delays and timetable only with it, and both with hub labels shuffled. None meets either bar. Hub transfers change by −0.0004 to +0.007 min on the test days (+0.0045 without the guard, which moved 7 routes), and missed connections by less than 0.01 points. At most one hub is named on the tune days and kept on the test days, a small one.

## Limits

- The searches in the first tables aimed at the city average; Part 1b aims at hubs with a guard. A search aimed at one hub alone was not tested.
- Hubs are defined by the hub rule only; street transfers near a hub are not counted here.
- Predicted times: 72% of test-day visits. A hub's coverage varies.
- Data from Metro Transit (see [Minneapolis](minneapolis.md#data-and-terms)); Metro Transit does not endorse ROTR.
