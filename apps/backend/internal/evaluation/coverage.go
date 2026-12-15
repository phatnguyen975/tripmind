package evaluation

// forecastDays is the forecast window: asOf and the six days after it.
const forecastDays = 7

// checkRain requires frozen rain for every requested hour of each date inside
// the forecast window, as the scorer does.
func checkRain(requestsPath string, requests []Request, weather frozenWeather, r *report) {
	if !weather.readable {
		return
	}
	for _, request := range requests {
		last := request.AsOf.AddDays(forecastDays - 1)
		for _, date := range request.Dates {
			if date.Before(request.AsOf) || last.Before(date) || weather.rejected[date] {
				continue
			}
			rain := weather.days[date]
			// The hours that the daily window touches.
			for hour := request.FromMinute / 60; hour < (request.ToMinute+59)/60; hour++ {
				if rain[hour] != nil {
					continue
				}
				r.add(Violation{File: requestsPath, Line: request.Line, Date: date.String(), Hour: &hour,
					Rule: weatherName + " has no rain value for a requested hour inside the forecast window"})
			}
		}
	}
}
