package main

import (
	"fmt"
	"lambda-func/app"
	"lambda-func/auth"
	"net/http"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
)

type GitProjects struct {
	ProjectID string `json:"projectID"`
}

// take in a payload and something with it
func HandleRequest(project GitProjects) (string, error) {
	if project.ProjectID == "" {
		return "", fmt.Errorf("There is no project")
	}

	return fmt.Sprintf("Succesfully called by - %s", project.ProjectID), nil
}

func main() {
	myAPP := app.NewApp()
	handler := myAPP.ApiHandler

	withCORS := func(resp events.APIGatewayProxyResponse, err error) (events.APIGatewayProxyResponse, error) {
		if resp.Headers == nil {
			resp.Headers = map[string]string{}
		}
		resp.Headers["Access-Control-Allow-Origin"] = "*"
		return resp, err
	}

	lambda.Start(func(request events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
		switch request.Resource {
		case "/project":
			switch request.HTTPMethod {
			case "GET":
				return withCORS(handler.ListProjects(request))
			case "POST":
				if resp, ok := auth.Authorize(request); !ok {
					return withCORS(resp, nil)
				}
				return withCORS(handler.CreateProject(request))
			default:
				return withCORS(events.APIGatewayProxyResponse{
					StatusCode: http.StatusMethodNotAllowed,
					Body:       "Method Not Allowed",
				}, nil)
			}
		case "/project/{projectID}":
			switch request.HTTPMethod {
			case "GET":
				return withCORS(handler.GetProject(request))
			case "PUT":
				if resp, ok := auth.Authorize(request); !ok {
					return withCORS(resp, nil)
				}
				return withCORS(handler.EditProject(request))
			case "DELETE":
				if resp, ok := auth.Authorize(request); !ok {
					return withCORS(resp, nil)
				}
				return withCORS(handler.DeleteProject(request))
			default:
				return withCORS(events.APIGatewayProxyResponse{
					StatusCode: http.StatusMethodNotAllowed,
					Body:       "Method Not Allowed",
				}, nil)
			}
		default:
			return withCORS(events.APIGatewayProxyResponse{
				StatusCode: http.StatusNotFound,
				Body:       "Not Found",
			}, nil)
		}
	})
}
