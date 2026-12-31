# Leipzig Gophers, 2026 season

Inputs for `demo/year-2026.tape` (and the `mty-seed2026` seeder). Extracted from
the real group's data, abbreviated to one line per meetup:

| file           | source                                                              |
| -------------- | ------------------------------------------------------------------- |
| `events.tsv`   | `content/posts/meetup-*-wrapup.md` (titles, dates, venue, topics)   |
| `monthly.tsv`  | `*_members_group_stats.csv`, `*_rsvps_group_stats.csv`, `*_joins_group_stats.csv` |
| `feedback.tsv` | `feedback.txt`                                                      |

Notes:

- `going` is the number of RSVPs recorded on meetup.com between the previous
  meetup and this one, so it sums to 133 (the remaining 14 of the year's 147
  RSVPs came after the last meetup).
- `monthly.tsv` holds month-end member totals plus RSVPs and joins per month.
- `feedback.tsv` has one row per feedback entry; all scores are 5/5. Names are
  dropped, attendees appear as `gopher-nn`; only the tag text is kept.
- The meetups: #57 (Jan 27), #58 (Mar 31), #59 (Apr 28), #60 (May 26),
  Rust × Go (Jun 16), #61 in Halle (Oct 27). No meetups Jul–Sep, one in Nov.
