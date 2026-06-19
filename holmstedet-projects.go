package main

import (
	"fmt"

	"github.com/aws/aws-cdk-go/awscdk/v2"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsapigateway"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsdynamodb"
	"github.com/aws/aws-cdk-go/awscdk/v2/awsiam"
	"github.com/aws/aws-cdk-go/awscdk/v2/awslambda"
	"github.com/aws/constructs-go/constructs/v10"
	"github.com/aws/jsii-runtime-go"
)

// SSM parameters holding the admin write config. Both values are created
// out-of-band (see the deploy notes) so they never land in this stack, the
// synthesized CloudFormation template, or git:
//
//	adminTokenParam  SecureString — the bearer token that gates writes.
//	adminIPsParam    String — optional comma-separated IP/CIDR allowlist
//	                 (e.g. "203.0.113.4/32"). Empty/absent = token-only. Update
//	                 it in SSM when your home IP rotates; no redeploy needed.
const (
	adminTokenParam = "/holmstedet/admin-token"
	adminIPsParam   = "/holmstedet/admin-ips"
)

type HolmstedetProjectsStackProps struct {
	awscdk.StackProps
}

func NewHolmstedetProjectsStack(scope constructs.Construct, id string, props *HolmstedetProjectsStackProps) awscdk.Stack {
	var sprops awscdk.StackProps
	if props != nil {
		sprops = props.StackProps
	}
	stack := awscdk.NewStack(scope, &id, &sprops)

	// define the dynamodb table
	table := awsdynamodb.NewTable(stack, jsii.String("projectTable"), &awsdynamodb.TableProps{
		PartitionKey: &awsdynamodb.Attribute{
			Name: jsii.String("projectID"),
			Type: awsdynamodb.AttributeType_STRING,
		},
		TableName: jsii.String("holmstedProjectTable"),
	})

	// define the lambda here
	lambdaFunction := awslambda.NewFunction(stack, jsii.String("projectLambdaFunction"), &awslambda.FunctionProps{
		Runtime: awslambda.Runtime_PROVIDED_AL2023(),
		Code:    awslambda.AssetCode_FromAsset(jsii.String("lambda/function.zip"), nil),
		Handler: jsii.String("main"),
		Environment: &map[string]*string{
			"ADMIN_TOKEN_PARAM": jsii.String(adminTokenParam),
			"ADMIN_IPS_PARAM":   jsii.String(adminIPsParam),
		},
	})

	// Allow the Lambda to read the admin config from SSM. The values themselves
	// are created out-of-band, so they never land in this stack, the
	// CloudFormation template, or git. Scoped to the /holmstedet/ path prefix.
	lambdaFunction.AddToRolePolicy(awsiam.NewPolicyStatement(&awsiam.PolicyStatementProps{
		Actions: jsii.Strings("ssm:GetParameter"),
		Resources: &[]*string{
			stack.FormatArn(&awscdk.ArnComponents{
				Service:      jsii.String("ssm"),
				Resource:     jsii.String("parameter"),
				ResourceName: jsii.String("holmstedet/*"),
			}),
		},
	}))
	// Decrypt the SecureString — scoped so the role can only use KMS via SSM.
	lambdaFunction.AddToRolePolicy(awsiam.NewPolicyStatement(&awsiam.PolicyStatementProps{
		Actions:   jsii.Strings("kms:Decrypt"),
		Resources: jsii.Strings("*"),
		Conditions: &map[string]interface{}{
			"StringEquals": map[string]interface{}{
				"kms:ViaService": fmt.Sprintf("ssm.%s.amazonaws.com", *stack.Region()),
			},
		},
	}))

	// define the apigateway
	apiGateway := awsapigateway.NewRestApi(stack, jsii.String("projectGateWay"), &awsapigateway.RestApiProps{
		DefaultCorsPreflightOptions: &awsapigateway.CorsOptions{
			AllowHeaders: jsii.Strings("Content-Type", "Authorization"),
			AllowMethods: jsii.Strings("POST", "GET", "PUT", "DELETE", "OPTIONS", "UPDATE"),
			AllowOrigins: jsii.Strings("*"),
		},
		DeployOptions: &awsapigateway.StageOptions{
			LoggingLevel: awsapigateway.MethodLoggingLevel_INFO,
		},
		EndpointConfiguration: &awsapigateway.EndpointConfiguration{
			Types: &[]awsapigateway.EndpointType{awsapigateway.EndpointType_REGIONAL},
		},
	})

	// integrate the routes + methods to this endpoint
	// Lambda Integration
	lambdaIntegration := awsapigateway.NewLambdaIntegration(lambdaFunction, nil)

	// /project resource
	projectResource := apiGateway.Root().AddResource(jsii.String("project"), nil)

	// GET /project -- list all projects
	projectResource.AddMethod(jsii.String("GET"), lambdaIntegration, nil)

	// POST /project -- create new project
	projectResource.AddMethod(jsii.String("POST"), lambdaIntegration, nil)

	// /project/{projectID} resource for GET, PUT, DELETE
	projectIdResource := projectResource.AddResource(jsii.String("{projectID}"), nil)

	// GET /project/{projectID} -- get project by ID
	projectIdResource.AddMethod(jsii.String("GET"), lambdaIntegration, nil)

	// PUT /project/{projectID} -- update project by ID
	projectIdResource.AddMethod(jsii.String("PUT"), lambdaIntegration, nil)

	// DELETE /project/{projectID} -- delete project by ID
	projectIdResource.AddMethod(jsii.String("DELETE"), lambdaIntegration, nil)

	table.GrantReadWriteData(lambdaFunction)

	return stack
}

func main() {
	defer jsii.Close()

	app := awscdk.NewApp(nil)

	NewHolmstedetProjectsStack(app, "HolmstedetProjectsStack", &HolmstedetProjectsStackProps{
		awscdk.StackProps{
			Env: env(),
		},
	})

	app.Synth(nil)
}

func env() *awscdk.Environment {
	return nil
}
