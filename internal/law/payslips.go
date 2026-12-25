package law

import "github.com/eigen-hq/eigen-hr/internal/civil"

// PayslipFrom is the oldest month whose payslips may stay on a day: they are
// booking records, kept for eight years after the end of their year
// (section 147 (3) AO, since 2025).
func PayslipFrom(today civil.Date) civil.Date { return civil.YearStart(today.Year() - 8) }

// PayslipTo is when the payslip of a month goes.
func PayslipTo(month civil.Date) civil.Date { return civil.YearEnd(month.Year() + 8) }
