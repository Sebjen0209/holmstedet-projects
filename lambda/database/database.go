package database

import (
	"fmt"
	"lambda-func/types"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/dynamodb"
	"github.com/aws/aws-sdk-go/service/dynamodb/dynamodbattribute"
	"github.com/google/uuid"
)

const (
	TABLE_NAME = "holmstedProjectTable"
)

type ProjectStore interface {
	DoesProjectExist(string) (bool, error)
	InsertProject(types.Project) error
	GetProject(string) (types.Project, error)
	ListProjects() ([]types.Project, error)
	DeleteProject(string) error
	EditProject(string, types.Project) (types.Project, error)
}

type DynamoDBClient struct {
	databaseStore *dynamodb.DynamoDB
}

func NewDynamoDBClient() *DynamoDBClient {
	dbSession := session.Must(session.NewSession())
	db := dynamodb.New(dbSession)

	return &DynamoDBClient{
		databaseStore: db,
	}
}

func (d *DynamoDBClient) DoesProjectExist(projectID string) (bool, error) {
	result, err := d.databaseStore.GetItem(&dynamodb.GetItemInput{
		TableName: aws.String(TABLE_NAME),
		Key: map[string]*dynamodb.AttributeValue{
			"projectID": {
				S: aws.String(projectID),
			},
		},
	})

	if err != nil {
		return true, err
	}

	if result.Item == nil {
		return false, nil
	}

	return true, nil
}

func (d *DynamoDBClient) InsertProject(project types.Project) error {
	if project.ProjectID == "" {
		project.ProjectID = uuid.New().String()
	}

	// Marshal the whole struct (including the optional nested case study) so we
	// don't have to hand-map every attribute — MarshalMap walks nested
	// lists/maps for us using the json struct tags.
	av, err := dynamodbattribute.MarshalMap(project)
	if err != nil {
		return err
	}

	_, err = d.databaseStore.PutItem(&dynamodb.PutItemInput{
		TableName: aws.String(TABLE_NAME),
		Item:      av,
	})
	if err != nil {
		return err
	}
	return nil
}

func (d *DynamoDBClient) GetProject(projectID string) (types.Project, error) {
	var project types.Project
	result, err := d.databaseStore.GetItem(&dynamodb.GetItemInput{
		TableName: aws.String(TABLE_NAME),
		Key: map[string]*dynamodb.AttributeValue{
			"projectID": {
				S: aws.String(projectID),
			},
		},
	})

	if err != nil {
		return project, err
	}

	if result.Item == nil {
		return project, fmt.Errorf("Project not found")
	}

	err = dynamodbattribute.UnmarshalMap(result.Item, &project)
	if err != nil {
		return project, err
	}
	return project, nil
}

func (d *DynamoDBClient) ListProjects() ([]types.Project, error) {
	result, err := d.databaseStore.Scan(&dynamodb.ScanInput{
		TableName: aws.String(TABLE_NAME),
	})
	if err != nil {
		return nil, err
	}

	var projects []types.Project
	err = dynamodbattribute.UnmarshalListOfMaps(result.Items, &projects)
	if err != nil {
		return nil, err
	}

	return projects, nil
}

func (d *DynamoDBClient) DeleteProject(projectID string) error {
	item := &dynamodb.DeleteItemInput{
		TableName: aws.String(TABLE_NAME),
		Key: map[string]*dynamodb.AttributeValue{
			"projectID": {
				S: aws.String(projectID),
			},
		},
	}

	_, err := d.databaseStore.DeleteItem(item)

	if err != nil {
		return err
	}

	return nil
}

func (d *DynamoDBClient) EditProject(projectID string, updatedProject types.Project) (types.Project, error) {
	// Full-item replace: the project now carries a nested, variable-shape case
	// study, so a fixed "SET title, description, repo" expression can't express
	// it. PutItem on the same key overwrites the whole record with the edited
	// version (the caller sends the complete object, including its case study).
	updatedProject.ProjectID = projectID

	av, err := dynamodbattribute.MarshalMap(updatedProject)
	if err != nil {
		return types.Project{}, err
	}

	_, err = d.databaseStore.PutItem(&dynamodb.PutItemInput{
		TableName: aws.String(TABLE_NAME),
		Item:      av,
	})
	if err != nil {
		return types.Project{}, err
	}

	return updatedProject, nil
}
