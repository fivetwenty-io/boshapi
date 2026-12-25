package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	nethttp "net/http"
	"net/url"

	"github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
)

// eventNotFoundAnswer is the body of the director's 404 for an event it does
// not hold.
const eventNotFoundAnswer = "Event not found"

type eventsClient struct {
	httpClient *http.Client
}

// NewEventsClient creates a new events client.
func NewEventsClient(httpClient *http.Client) boshapi.EventsClient {
	return &eventsClient{httpClient: httpClient}
}

func (c *eventsClient) List(ctx context.Context, opts *boshapi.EventListOptions) ([]boshapi.Event, error) {
	var query url.Values

	if opts != nil {
		query = opts.ToValues()
	}

	resp, err := c.httpClient.Get(ctx, "/events", query)
	if err != nil {
		return nil, fmt.Errorf("listing events: %w", err)
	}

	var events []boshapi.Event

	if err := json.Unmarshal(resp.Body, &events); err != nil {
		return nil, fmt.Errorf("parsing events: %w", err)
	}

	return events, nil
}

func (c *eventsClient) Get(ctx context.Context, id string) (*boshapi.Event, error) {
	if err := checkPathSegments("Events().Get", "id", id); err != nil {
		return nil, err
	}

	if !isDecimal(id) {
		return nil, fmt.Errorf("getting an event: %w; %q is not a decimal integer and nothing was sent. "+
			"Pass the ID that List reports for the event", boshapi.ErrEventIDInvalid, id)
	}

	path := "/events/" + url.PathEscape(id)

	resp, err := c.httpClient.Get(ctx, path, nil)
	if err != nil {
		// The events controller answers a missing event with this text, which
		// tells it apart from the 404 of a route the director does not serve.
		var apiErr *boshapi.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == nethttp.StatusNotFound && apiErr.Code == 0 &&
			apiErr.Description == eventNotFoundAnswer {
			return nil, &boshapi.EventNotFoundError{ID: id, Err: apiErr}
		}

		return nil, fmt.Errorf("getting event %s: %w", id, err)
	}

	var event boshapi.Event

	if err := json.Unmarshal(resp.Body, &event); err != nil {
		return nil, fmt.Errorf("parsing event: %w", err)
	}

	return &event, nil
}

func (c *eventsClient) Create(ctx context.Context, req *boshapi.CreateEventRequest) error {
	// The director refuses a missing field with a 400 and keeps an empty one,
	// then drops it when it reads the event back, so an empty value is
	// refused here.
	var missing string

	switch {
	case req == nil:
		missing = "the request"
	case req.Action == "":
		missing = "Action"
	case req.ObjectType == "":
		missing = "ObjectType"
	case req.ObjectName == "":
		missing = "ObjectName"
	}

	if missing != "" {
		return fmt.Errorf("creating event: %w; nothing was sent. %s is empty", boshapi.ErrEventFieldRequired, missing)
	}

	_, err := c.httpClient.Post(ctx, "/events", req)
	if err != nil {
		return fmt.Errorf("creating event: %w", err)
	}

	return nil
}
