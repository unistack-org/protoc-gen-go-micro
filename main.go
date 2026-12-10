package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/pluginpb"
)

var (
	flagSet           = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	flagDebug         = flagSet.Bool("debug", false, "debug output")
	flagStandalone    = flagSet.Bool("standalone", false, "generate file to standalone dir")
	flagFieldaligment = flagSet.Bool("fieldaligment", false, "align struct fields in generated code")
	flagComponents    = flagSet.String("components", "micro|rpc|http|client|server|openapiv3|graphql", "specify components to generate")
	flagTagPath       = flagSet.String("tag_path", "", "tag rewriting dir")
	flagOpenapiFile   = flagSet.String("openapi_file", "apidocs.swagger.yaml", "openapi file name")
	flagGraphqlFile   = flagSet.String("graphql_file", "schema.graphqls", "graphql file name")
	flagReflection    = flagSet.Bool("reflection", false, "enable server reflection support")
	flagHelp          = flagSet.Bool("help", false, "display help message")
)

func main() {
	if *flagHelp {
		flagSet.PrintDefaults()
		return
	}

	g := &Generator{}

	opts := &protogen.Options{
		ParamFunc: flagSet.Set,
	}

	opts.Run(g.Generate)
}

type Generator struct {
	components    string
	standalone    bool
	debug         bool
	fieldaligment bool
	tagPath       string
	openapiFile   string
	graphqlFile   string
	reflection    bool
	plugin        *protogen.Plugin
	// samePackage marks components that generate a service implementation
	// (rpc/http) together with the "micro" component: in that case the impl
	// file belongs to the same package as the generated interfaces (v3
	// bridge layout), so service-interface references stay local and only
	// message references are qualified to the proto package.
	samePackage bool
}

func (g *Generator) Generate(plugin *protogen.Plugin) error {
	var err error

	g.plugin = plugin
	g.standalone = *flagStandalone
	g.debug = *flagDebug
	g.components = *flagComponents
	g.fieldaligment = *flagFieldaligment
	g.tagPath = *flagTagPath
	g.openapiFile = *flagOpenapiFile
	g.graphqlFile = *flagGraphqlFile
	g.reflection = *flagReflection
	plugin.SupportedFeatures = uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL)

	genClient := true
	genServer := true
	var genNone bool

	if strings.Contains(g.components, "server") {
		genServer = true
	}
	if strings.Contains(g.components, "client") {
		genClient = true
	}
	if strings.Contains(g.components, "none") {
		genNone = true
	}
	if strings.Contains(g.components, "rpc") || strings.Contains(g.components, "http") {
		if !genServer && !genClient && !genNone {
			genServer = true
			genClient = true
		}
	}
	g.samePackage = strings.Contains(g.components, "micro")

	// Protoc passes a slice of File structs for us to process
	for _, component := range strings.Split(g.components, "|") {
		switch component {
		case "server", "client":
			continue
		case "micro":
			err = g.microGenerate(component, plugin, genClient, genServer)
			if err == nil {
				err = g.writeErrors(plugin)
			}
		case "http":
			err = g.httpGenerate(component, plugin, genClient, genServer)
		case "grpc", "drpc", "rpc":
			err = g.rpcGenerate(component, plugin, genClient, genServer)
		case "gorilla":
			err = g.gorillaGenerate(component, plugin)
		case "chi":
			err = g.chiGenerate(component, plugin)
		case "openapiv3":
			err = g.openapiv3Generate(plugin)
		case "graphqls":
			err = g.graphqlsGenerate(plugin)
		case "graphql":
			err = g.graphqlGenerate(plugin)
		case "none":
			break
		default:
			err = fmt.Errorf("unknown component: %s", component)
		}

		if err != nil {
			plugin.Error(err)
			return err
		}

	}

	if err = g.astGenerate(plugin); err != nil {
		plugin.Error(err)
		return err
	}

	return nil
}
